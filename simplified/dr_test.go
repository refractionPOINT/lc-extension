package simplified

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/refractionPOINT/go-limacharlie/limacharlie"
	"github.com/refractionPOINT/lc-extension/common"
	"github.com/refractionPOINT/lc-extension/core"
	"github.com/refractionPOINT/lc-extension/simulator"
	"github.com/stretchr/testify/require"
)

func TestSuppression(t *testing.T) {
	a := []byte(`{"respond":[{"action":"report", "name": "XXX"}]}`)
	d := limacharlie.Dict{}
	if err := json.Unmarshal(a, &d); err != nil {
		panic(err)
	}

	final := fmt.Sprintf("%#v", addSuppression(d, "1h"))
	expected := `limacharlie.Dict{"respond":[]interface {}{map[string]interface {}{"action":"report", "name":"XXX", "suppression":limacharlie.Dict{"is_global":false, "keys":[]string{"XXX"}, "max_count":1, "period":"1h"}}}}`
	if final != expected {
		t.Errorf("unexpected suppression: %s\n!=\n%s", final, expected)
	}
}

func TestLogFailedRuleRemovalsSkipsRulesAlreadyGone(t *testing.T) {
	logger := &recordingLogger{}

	logFailedRuleRemovals(logger, []limacharlie.BatchResponse{
		{},
		{Error: "lc_error_code:RECORD_NOT_FOUND - record name 'dr-general:oid:gone'"},
		{Error: "lc_error_code:UNAUTHORIZED"},
	})

	require.Equal(t, []string{"failed to remove rule: lc_error_code:UNAUTHORIZED"}, logger.errors)
}

// newConfigChangedExtension is a RuleExtension with ownHandler (may be nil) as
// the extension's own config_changed handler.
func newConfigChangedExtension(t *testing.T, ownHandler core.EventCallback) *core.Extension {
	t.Helper()
	l := newTestRuleExtension(&recordingLogger{}, nil)
	l.SecretKey = "test-secret"
	if ownHandler != nil {
		l.EventHandlers = map[common.EventName]core.EventCallback{common.EventTypes.ConfigChanged: ownHandler}
	}
	x, err := l.Init()
	require.NoError(t, err)
	return x
}

// What the platform reads to decide that the extension gets the event.
func TestRuleExtensionDeclaresConfigChanged(t *testing.T) {
	schema, err := simulator.New(newConfigChangedExtension(t, nil)).SendSchemaRequest()
	require.NoError(t, err)
	require.Contains(t, schema.RequiredEvents, common.EventTypes.ConfigChanged)
	// The run it starts sends "trigger", so update_rules must declare it.
	require.Contains(t, schema.Request["update_rules"].ParameterDefinitions.Fields, common.SchemaKey("trigger"))
}

func TestRuleExtensionConfigChangedRunsUpdateRules(t *testing.T) {
	x := newConfigChangedExtension(t, nil)
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{Conf: limacharlie.Dict{"global_suppression_time": "2h"}})
	require.Empty(t, resp.Error)
	require.Equal(t, []common.ContinuationRequest{{
		InDelaySeconds: 1,
		Action:         "update_rules",
		State:          limacharlie.Dict{"trigger": ruleUpdateTriggerConfigChanged},
	}}, resp.Continuations)

	// The state is the request of update_rules: it must decode to the trigger.
	b, err := json.Marshal(resp.Continuations[0].State)
	require.NoError(t, err)
	req := ruleUpdateRequest{}
	require.NoError(t, json.Unmarshal(b, &req))
	require.Equal(t, ruleUpdateTriggerConfigChanged, req.Trigger)
}

// The extension's own handler does not replace the update of the rules, and
// what it answers is kept.
func TestRuleExtensionConfigChangedKeepsOwnHandlerAnswer(t *testing.T) {
	called := 0
	x := newConfigChangedExtension(t, func(ctx context.Context, params core.EventCallbackParams) common.Response {
		called++
		return common.Response{Continuations: []common.ContinuationRequest{{InDelaySeconds: 5, Action: "own_action"}}}
	})
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{})
	require.Equal(t, 1, called)
	require.Empty(t, resp.Error)
	require.Len(t, resp.Continuations, 2)
	require.Equal(t, common.ActionName("own_action"), resp.Continuations[0].Action)
	require.Equal(t, common.ActionName("update_rules"), resp.Continuations[1].Action)
}

func TestRuleExtensionConfigChangedHandlerErrorStops(t *testing.T) {
	x := newConfigChangedExtension(t, func(ctx context.Context, params core.EventCallbackParams) common.Response {
		return common.Response{Error: "refused"}
	})
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{})
	require.Equal(t, "refused", resp.Error)
	require.Empty(t, resp.Continuations)
}

// The run that a config_changed event starts does nothing in an org whose
// recurring update rule is gone (an unsubscribe removes it). Every other run
// goes on.
func TestRuleExtensionConfigChangeAfterUnsubscribe(t *testing.T) {
	l := newTestRuleExtension(&recordingLogger{}, nil)
	l.ruleName = "ext-ext-test-update"
	fromEvent := &ruleUpdateRequest{Trigger: ruleUpdateTriggerConfigChanged}
	subscribed := &fakeHive{stored: map[string]limacharlie.HiveData{l.ruleName: {}}}
	unsubscribed := &fakeHive{}

	require.True(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", fromEvent))
	require.False(t, l.isConfigChangeAfterUnsubscribe(subscribed, "oid", fromEvent))
	// The scheduled run and the run after a subscribe carry no trigger.
	require.False(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", &ruleUpdateRequest{}))
	// An extension that calls the handler itself passes no request.
	require.False(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", nil))
	// A rule that cannot be read is not a rule that is gone.
	require.False(t, l.isConfigChangeAfterUnsubscribe(errGetter{errors.New("UNAUTHORIZED")}, "oid", fromEvent))
}

type errGetter struct{ err error }

func (g errGetter) Get(limacharlie.HiveArgs) (*limacharlie.HiveData, error) { return nil, g.err }
