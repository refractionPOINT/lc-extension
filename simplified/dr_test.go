package simplified

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/refractionPOINT/go-limacharlie/limacharlie"
	"github.com/refractionPOINT/lc-extension/common"
	"github.com/refractionPOINT/lc-extension/core"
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

func TestRuleExtensionConfigChangedRunsUpdateRules(t *testing.T) {
	l := newTestRuleExtension(&recordingLogger{}, nil)
	l.SecretKey = "test-secret"
	x, err := l.Init()
	require.NoError(t, err)
	require.Contains(t, x.RequiredEvents, common.EventTypes.ConfigChanged)

	h, ok := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged]
	require.True(t, ok, "no config_changed handler")
	resp := h(context.Background(), core.EventCallbackParams{Conf: limacharlie.Dict{"global_suppression_time": "2h"}})
	require.Empty(t, resp.Error)
	require.Len(t, resp.Continuations, 1)
	require.Equal(t, "update_rules", resp.Continuations[0].Action)
}

func TestRuleExtensionConfigChangedHandlerErrorStops(t *testing.T) {
	l := newTestRuleExtension(&recordingLogger{}, nil)
	l.SecretKey = "test-secret"
	l.EventHandlers = map[common.EventName]core.EventCallback{
		common.EventTypes.ConfigChanged: func(ctx context.Context, params core.EventCallbackParams) common.Response {
			return common.Response{Error: "refused"}
		},
	}
	x, err := l.Init()
	require.NoError(t, err)
	resp := x.Callbacks.EventHandlers[common.EventTypes.ConfigChanged](context.Background(), core.EventCallbackParams{})
	require.Equal(t, "refused", resp.Error)
	require.Empty(t, resp.Continuations)
}
