package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/refractionPOINT/go-limacharlie/limacharlie"
	"github.com/refractionPOINT/lc-extension/common"
)

func requestFor(action string) common.Message {
	return common.Message{
		Version:        PROTOCOL_VERSION,
		IdempotencyKey: testIdem,
		Request: &common.RequestMessage{
			Org:    common.OrgAccessData{OID: "oid-test", JWT: "jwt", Ident: testIdent},
			Action: action,
			Data:   limacharlie.Dict{},
			Config: limacharlie.Dict{},
		},
	}
}

// Only a handler knows what it did, so the mark reaches the wire exactly when the handler set it.
func TestNotAppliedIsTheHandlersToSay(t *testing.T) {
	for _, marked := range []bool{true, false} {
		ext, ms := newTestExtension(t)
		ext.Callbacks.RequestHandlers = map[common.ActionName]RequestCallback{
			testAction: {Callback: func(context.Context, RequestCallbackParams) common.Response {
				return common.Response{Error: "refused", NotApplied: marked}
			}},
		}
		rec := serveMessage(t, ext, requestFor(testAction))
		ms.Close()
		var m map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("body %s: %v", rec.Body.String(), err)
		}
		v, present := m["not_applied"]
		if m["error"] != "refused" || present != marked || (marked && v != true) {
			t.Fatalf("marked=%v: %s", marked, rec.Body.String())
		}
	}
}

// A new SDK version must not change the error code that callers of an existing Extension get.
func TestNotAppliedIsNeverSetByTheSDK(t *testing.T) {
	ext, ms := newTestExtension(t)
	defer ms.Close()
	rec := serveMessage(t, ext, requestFor("no-such-action"))
	var m map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %s: %v", rec.Body.String(), err)
	}
	if text, _ := m["error"].(string); text == "" {
		t.Fatalf("an unknown action was not refused: %s", rec.Body.String())
	}
	if _, present := m["not_applied"]; present {
		t.Fatalf("the SDK set the mark by itself: %s", rec.Body.String())
	}
}

// The platform reads the flag from the schema the extension serves, so the wire name is a contract.
func TestRequestSchemaReadOnlyWireName(t *testing.T) {
	b, err := json.Marshal(common.RequestSchema{IsReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["is_read_only"] != true {
		t.Fatalf("schema wire form = %s", b)
	}
}
