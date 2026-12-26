package simplified

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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

// The names that the platform sees, not the SDK's own constants.
const (
	updateRulesAction = "update_rules"
	triggerField      = "trigger"
)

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
	sim := simulator.New(newConfigChangedExtension(t, nil))
	defer sim.Close()
	schema, err := sim.SendSchemaRequest()
	require.NoError(t, err)
	// The name as the platform sends it, not the SDK constant.
	require.Contains(t, schema.RequiredEvents, common.EventName("config_changed"))
	// The run it starts sends "trigger" as a string, and the schema says so.
	trigger, ok := schema.Request[updateRulesAction].ParameterDefinitions.Fields[triggerField]
	require.True(t, ok)
	require.Equal(t, common.SchemaDataTypes.String, trigger.DataType)
	require.Empty(t, schema.Request[updateRulesAction].ParameterDefinitions.Requirements)
}

func TestRuleExtensionConfigChangedRunsUpdateRules(t *testing.T) {
	x := newConfigChangedExtension(t, nil)
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{Conf: limacharlie.Dict{"global_suppression_time": "2h"}})
	require.Empty(t, resp.Error)
	require.Equal(t, []common.ContinuationRequest{{
		InDelaySeconds: 1,
		Action:         updateRulesAction,
		State:          limacharlie.Dict{triggerField: ruleUpdateTriggerConfigChanged},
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
	metrics := &common.MetricReport{IdempotentKey: "k"}
	x := newConfigChangedExtension(t, func(ctx context.Context, params core.EventCallbackParams) common.Response {
		called++
		return common.Response{
			Data:          "own data",
			Metrics:       metrics,
			Continuations: []common.ContinuationRequest{{InDelaySeconds: 5, Action: "own_action"}},
		}
	})
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{})
	require.Equal(t, 1, called)
	require.Empty(t, resp.Error)
	require.Equal(t, "own data", resp.Data)
	require.Same(t, metrics, resp.Metrics)
	require.Len(t, resp.Continuations, 2)
	require.Equal(t, common.ActionName("own_action"), resp.Continuations[0].Action)
	require.Equal(t, common.ActionName(updateRulesAction), resp.Continuations[1].Action)
}

// An own handler that already asks for update_rules gets that run only.
func TestRuleExtensionConfigChangedOwnUpdateRulesIsNotDoubled(t *testing.T) {
	own := common.ContinuationRequest{InDelaySeconds: 30, Action: updateRulesAction, State: limacharlie.Dict{}}
	x := newConfigChangedExtension(t, func(ctx context.Context, params core.EventCallbackParams) common.Response {
		return common.Response{Continuations: []common.ContinuationRequest{own}}
	})
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{})
	require.Equal(t, []common.ContinuationRequest{own}, resp.Continuations)
}

// The own handler can answer each event with the same slice, and that slice
// can have spare capacity. The answers must not share the added element.
func TestRuleExtensionConfigChangedDoesNotWriteToOwnSlice(t *testing.T) {
	shared := make([]common.ContinuationRequest, 1, 4)
	shared[0] = common.ContinuationRequest{Action: "own_action"}
	x := newConfigChangedExtension(t, func(ctx context.Context, params core.EventCallbackParams) common.Response {
		return common.Response{Continuations: shared}
	})
	h := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged]
	first := h(context.Background(), core.EventCallbackParams{})
	second := h(context.Background(), core.EventCallbackParams{})
	require.Len(t, first.Continuations, 2)
	require.Len(t, second.Continuations, 2)
	require.NotSame(t, &first.Continuations[1], &second.Continuations[1])
	require.Equal(t, common.ContinuationRequest{}, shared[:2][1])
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
	logger := &recordingLogger{}
	l := newTestRuleExtension(logger, nil)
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
	require.False(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", (*ruleUpdateRequest)(nil)))
	// An extension that registered the handler without the RequestStruct
	// gets the request as a Dict.
	require.True(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", limacharlie.Dict{triggerField: "config_changed"}))
	require.True(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", map[string]interface{}{triggerField: "config_changed"}))
	require.False(t, l.isConfigChangeAfterUnsubscribe(unsubscribed, "oid", limacharlie.Dict{}))
	require.Empty(t, logger.warnings)
	// A rule that cannot be read is not a rule that is gone. An extension
	// with no permission to read it gets no warning for each run.
	require.False(t, l.isConfigChangeAfterUnsubscribe(errGetter{errors.New("UNAUTHORIZED")}, "oid", fromEvent))
	require.Empty(t, logger.warnings)
	// For another error, the log says that the run has no check.
	require.False(t, l.isConfigChangeAfterUnsubscribe(errGetter{errors.New("INTERNAL_ERROR")}, "oid", fromEvent))
	require.Len(t, logger.warnings, 1)
	require.Contains(t, logger.warnings[0], "INTERNAL_ERROR")
}

const configChangedTestOID = "11111111-2222-3333-4444-555555555555"

// ruleBatches is the number of rule write batches that the mock platform got.
func ruleBatches(ms *limacharlie.MockServer) int {
	n := 0
	for _, c := range ms.Calls() {
		if c.Method == "POST" && strings.TrimSuffix(c.Path, "/") == "/v1/hive" {
			n++
		}
	}
	return n
}

// The complete path against a mock platform: the event makes a continuation,
// and the update_rules run of that continuation writes the rules in a
// subscribed org and writes nothing after an unsubscribe.
func TestRuleExtensionConfigChangedEndToEnd(t *testing.T) {
	for _, tc := range []struct {
		name string
		// rewire changes the extension after Init, as an extension can do.
		rewire func(x *core.Extension)
	}{
		{name: "handler as the SDK registers it", rewire: func(*core.Extension) {}},
		{name: "handler registered again without the RequestStruct", rewire: func(x *core.Extension) {
			x.Callbacks.RequestHandlers[updateRulesAction] = core.RequestCallback{Callback: x.Callbacks.RequestHandlers[updateRulesAction].Callback}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newTestRuleExtension(&recordingLogger{}, map[RuleName]RuleInfo{
				"r1": {Data: limacharlie.Dict{
					"detect":  limacharlie.Dict{"event": "NEW_PROCESS", "op": "is windows"},
					"respond": []limacharlie.Dict{{ruleActionKey: "report", "name": "x"}},
				}},
			})
			l.SecretKey = "test-secret"
			x, err := l.Init()
			require.NoError(t, err)
			tc.rewire(x)

			ms := limacharlie.NewMockServer(configChangedTestOID)
			defer ms.Close()
			sim := simulator.New(x, simulator.WithMockServer(configChangedTestOID, ms))
			defer sim.Close()
			hasUpdateRule := func() bool {
				_, ok := ms.HiveStore[updateRuleHive+"/"+configChangedTestOID]["ext-ext-test-update"]
				return ok
			}

			resp, err := sim.SendSubscribe(configChangedTestOID, nil)
			require.NoError(t, err)
			require.Empty(t, resp.Error)
			require.True(t, hasUpdateRule())

			sim.ResetContinuations()
			resp, err = sim.SendConfigChanged(configChangedTestOID, &simulator.EventOptions{Data: limacharlie.Dict{"op": "set"}})
			require.NoError(t, err)
			require.Empty(t, resp.Error)
			continuations := sim.Continuations()
			require.Len(t, continuations, 1)

			// Subscribed: the run writes the rules.
			ms.ResetCalls()
			resp, err = sim.ExecuteContinuation(continuations[0])
			require.NoError(t, err)
			require.Empty(t, resp.Error)
			require.Equal(t, 1, ruleBatches(ms))

			// Unsubscribed in the delay: the same run writes nothing, and
			// it is not an error (an error would be sent again).
			resp, err = sim.SendUnsubscribe(configChangedTestOID, nil)
			require.NoError(t, err)
			require.Empty(t, resp.Error)
			require.False(t, hasUpdateRule())
			ms.ResetCalls()
			resp, err = sim.ExecuteContinuation(continuations[0])
			require.NoError(t, err)
			require.Empty(t, resp.Error)
			require.Equal(t, 0, ruleBatches(ms))
			require.False(t, hasUpdateRule())

			// A run with no trigger is not changed: it goes on.
			ms.ResetCalls()
			resp, err = sim.SendRequest(configChangedTestOID, updateRulesAction, limacharlie.Dict{}, nil)
			require.NoError(t, err)
			require.Empty(t, resp.Error)
			require.Equal(t, 1, ruleBatches(ms))
		})
	}
}

// storingHive applies rule writes the way Hive's set_record does: a write with
// no usr_mtd keeps the stored one, and a write under a stale etag is refused.
type storingHive struct {
	records limacharlie.HiveConfigData
	// beforeWrite, when set, runs between the read of the rules and the write.
	beforeWrite func()
	revision    int
}

func (h *storingHive) List(limacharlie.HiveArgs) (limacharlie.HiveConfigData, error) {
	listed := limacharlie.HiveConfigData{}
	for name, rec := range h.records {
		listed[name] = rec
	}
	return listed, nil
}

func (h *storingHive) NewBatch() ruleBatch { return &storingBatch{h: h} }

// put stores a record under a new etag.
func (h *storingHive) put(name string, rec limacharlie.HiveData) {
	h.revision++
	rec.SysMtd.Etag = fmt.Sprintf("etag-%d", h.revision)
	h.records[name] = rec
}

type storingBatch struct {
	h   *storingHive
	ops []func() string
}

func (b *storingBatch) SetRecord(record limacharlie.RecordID, config limacharlie.ConfigRecordMutation) {
	b.ops = append(b.ops, func() string {
		rec, ok := b.h.records[string(record.Name)]
		if ok && config.SysMtd != nil && config.SysMtd.Etag != "" && config.SysMtd.Etag != rec.SysMtd.Etag {
			return "ETAG_MISMATCH"
		}
		rec.Data = config.Data
		if config.UsrMtd != nil {
			rec.UsrMtd = *config.UsrMtd
		}
		b.h.put(string(record.Name), rec)
		return ""
	})
}

func (b *storingBatch) DelRecord(record limacharlie.RecordID) {
	b.ops = append(b.ops, func() string {
		delete(b.h.records, string(record.Name))
		return ""
	})
}

func (b *storingBatch) Execute() ([]limacharlie.BatchResponse, error) {
	if b.h.beforeWrite != nil && len(b.ops) != 0 {
		b.h.beforeWrite()
	}
	responses := make([]limacharlie.BatchResponse, len(b.ops))
	for i, op := range b.ops {
		responses[i].Error = op()
	}
	return responses, nil
}

const (
	// testRulesetTag is a tag that the ruleset gives its rules.
	testRulesetTag = "vendor"
	// The events that tell the content of a rule before and after an update.
	testOldContent = "NEW_PROCESS"
	testNewContent = "DNS_REQUEST"
)

func ruleOnEvent(event string) limacharlie.Dict {
	return limacharlie.Dict{
		"detect":  limacharlie.Dict{testEventKey: event, "op": "is windows"},
		"respond": []interface{}{map[string]interface{}{ruleActionKey: "report", "name": "x"}},
	}
}

// The organization decides whether an installed rule is enabled, and owns the
// rule's comment, expiry and extra tags. An update that changes the rule keeps
// all of it, whatever disable_by_default says.
func TestRuleUpdateKeepsWhatTheOrganizationSet(t *testing.T) {
	const ownTag, installed, added = "mine", "installed", "new"
	for _, tc := range []struct {
		name   string
		config ruleConfig
		// storedTags are the tags of the installed rule, wantTags those after.
		storedTags []string
		wantTags   []string
	}{
		{"enabled by default", ruleConfig{}, []string{testExtensionTag, testRulesetTag, ownTag}, []string{testExtensionTag, testRulesetTag, ownTag}},
		{"disabled by default", ruleConfig{DisableByDefault: true}, []string{testExtensionTag, testRulesetTag, ownTag}, []string{testExtensionTag, testRulesetTag, ownTag}},
		{"the update adds a tag", ruleConfig{DisableByDefault: true}, []string{testExtensionTag, ownTag}, []string{testExtensionTag, testRulesetTag, ownTag}},
		{"suppression time changed", ruleConfig{DisableByDefault: true, GlobalSuppressionTime: "1h"}, []string{testExtensionTag, testRulesetTag}, []string{testExtensionTag, testRulesetTag}},
	} {
		for _, enabled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, rule enabled=%v", tc.name, enabled), func(t *testing.T) {
				logger := &recordingLogger{}
				l := newTestRuleExtension(logger, map[RuleName]RuleInfo{
					installed: {Data: ruleOnEvent(testNewContent), Tags: []string{testRulesetTag}},
					added:     {Data: ruleOnEvent(testNewContent), Tags: []string{testRulesetTag}},
				})
				h := &storingHive{records: limacharlie.HiveConfigData{}}
				h.put(installed, limacharlie.HiveData{
					Data: ruleOnEvent(testOldContent),
					UsrMtd: limacharlie.UsrMtd{
						Enabled: enabled, Tags: tc.storedTags, Comment: "tuned by us", Expiry: 4102444800000,
					},
				})

				require.Empty(t, l.updateRules(context.Background(), h, "oid", tc.config).Error)
				require.Empty(t, logger.errors)

				got := h.records[installed]
				content, err := json.Marshal(got.Data)
				require.NoError(t, err)
				require.Contains(t, string(content), testNewContent)
				require.Equal(t, enabled, got.UsrMtd.Enabled)
				require.Equal(t, "tuned by us", got.UsrMtd.Comment)
				require.Equal(t, int64(4102444800000), got.UsrMtd.Expiry)
				require.ElementsMatch(t, tc.wantTags, got.UsrMtd.Tags)

				// Only a rule that is not installed yet follows the setting.
				require.Equal(t, !tc.config.DisableByDefault, h.records[added].UsrMtd.Enabled)
				require.ElementsMatch(t, []string{testExtensionTag, testRulesetTag}, h.records[added].UsrMtd.Tags)
			})
		}
	}
}

// A rule that the organization enables after the update read it, and before the
// update writes it, stays enabled.
func TestRuleUpdateDoesNotRevertAConcurrentChange(t *testing.T) {
	for _, tc := range []struct {
		name       string
		storedTags []string
		// isUpdated is whether this run still updates the rule. When it has to
		// write the metadata, it leaves the rule to the next run.
		isUpdated bool
	}{
		{"no tag to add", []string{testExtensionTag, testRulesetTag}, true},
		{"a tag to add", []string{testExtensionTag}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logger := &recordingLogger{}
			l := newTestRuleExtension(logger, map[RuleName]RuleInfo{"r": {Data: ruleOnEvent(testNewContent), Tags: []string{testRulesetTag}}})
			h := &storingHive{records: limacharlie.HiveConfigData{}}
			h.put("r", limacharlie.HiveData{Data: ruleOnEvent(testOldContent), UsrMtd: limacharlie.UsrMtd{Tags: tc.storedTags}})
			h.beforeWrite = func() {
				rec := h.records["r"]
				rec.UsrMtd.Enabled = true
				h.put("r", rec)
				h.beforeWrite = nil
			}

			l.updateRules(context.Background(), h, "oid", ruleConfig{DisableByDefault: true})
			require.True(t, h.records["r"].UsrMtd.Enabled)
			require.Equal(t, tc.isUpdated, areEqual(ruleOnEvent(testNewContent), h.records["r"].Data))
			require.Empty(t, logger.errors)
			require.Equal(t, !tc.isUpdated, len(logger.warnings) == 1, "a skipped rule is reported: %v", logger.warnings)

			// The next run finishes the update and keeps the rule enabled.
			l.updateRules(context.Background(), h, "oid", ruleConfig{DisableByDefault: true})
			require.True(t, h.records["r"].UsrMtd.Enabled)
			require.True(t, areEqual(ruleOnEvent(testNewContent), h.records["r"].Data))
			require.ElementsMatch(t, []string{testExtensionTag, testRulesetTag}, h.records["r"].UsrMtd.Tags)
		})
	}
}

type errGetter struct{ err error }

func (g errGetter) Get(limacharlie.HiveArgs) (*limacharlie.HiveData, error) { return nil, g.err }
