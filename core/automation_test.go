package core

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/refractionPOINT/go-limacharlie/limacharlie"
	"github.com/refractionPOINT/lc-extension/common"
)

// The rule that issued a request is platform-set data: the handler must see it, and it must survive
// being re-wrapped for another extension (the multiplexer), or a forwarded action would silently lose
// the attribution it was sent with.
const (
	automationTestRule = "general.rule"
	automationTestJWT  = "jwt"
	automationTestOID  = "oid-automation"
	aiTestAgent        = "triage"
	aiTestSession      = "sess-1"
)

func TestRequestHandlerReceivesAutomationRule(t *testing.T) {
	ext, ms := newTestExtension(t)
	defer ms.Close()

	params, rec := serveRequest(t, ext, common.Message{
		Version:        PROTOCOL_VERSION,
		IdempotencyKey: testIdem,
		Request: &common.RequestMessage{
			Org:            common.OrgAccessData{OID: automationTestOID, JWT: automationTestJWT, Ident: "DR:" + automationTestRule},
			Action:         testAction,
			Data:           limacharlie.Dict{"automation_rule": "forged"}, // user-controlled, must be ignored
			Config:         limacharlie.Dict{},
			AutomationRule: automationTestRule,
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if params.AutomationRule != automationTestRule {
		t.Fatalf("AutomationRule = %q, want the platform-set value", params.AutomationRule)
	}
	fwd := params.ToRequestMessage("other", common.OrgAccessData{OID: automationTestOID})
	if fwd.AutomationRule != automationTestRule {
		t.Fatalf("forwarded AutomationRule = %q, want it carried over", fwd.AutomationRule)
	}

	plain, _ := serveRequest(t, ext, common.Message{
		Version:        PROTOCOL_VERSION,
		IdempotencyKey: testIdem,
		Request: &common.RequestMessage{
			Org:    common.OrgAccessData{OID: automationTestOID, JWT: automationTestJWT, Ident: testIdent},
			Action: testAction,
			Data:   limacharlie.Dict{"automation_rule": "forged"},
			Config: limacharlie.Dict{},
		},
	})
	if plain.AutomationRule != "" {
		t.Fatalf("a request the platform did not mark as automation carried AutomationRule %q", plain.AutomationRule)
	}
}

// The manager learns the flag from the schema the extension serves, so the wire name is a contract.
func TestRequestSchemaAllowAutomationWireName(t *testing.T) {
	b, err := json.Marshal(common.RequestSchema{IsImpersonated: true, AllowAutomation: true})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["allow_automation"] != true || m["is_impersonated"] != true {
		t.Fatalf("schema wire form = %s", b)
	}
}

// The AI session identity is platform-set data like the automation rule: the handler must see it from the
// signed envelope only, and it must survive being re-wrapped for another extension.
func TestRequestHandlerReceivesAICaller(t *testing.T) {
	ext, ms := newTestExtension(t)
	defer ms.Close()

	forged := limacharlie.Dict{"ai_caller": map[string]interface{}{"agent": "forged", "session": "forged"}} // user-controlled, must be ignored
	params, rec := serveRequest(t, ext, common.Message{
		Version:        PROTOCOL_VERSION,
		IdempotencyKey: testIdem,
		Request: &common.RequestMessage{
			Org:      common.OrgAccessData{OID: automationTestOID, JWT: automationTestJWT, Ident: testIdent},
			Action:   testAction,
			Data:     forged,
			Config:   limacharlie.Dict{},
			AICaller: &common.AICaller{Agent: aiTestAgent, Session: aiTestSession},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if params.AICaller == nil || params.AICaller.Agent != aiTestAgent || params.AICaller.Session != aiTestSession {
		t.Fatalf("AICaller = %+v, want the platform-set value", params.AICaller)
	}
	fwd := params.ToRequestMessage("other", common.OrgAccessData{OID: automationTestOID})
	if fwd.AICaller == nil || *fwd.AICaller != *params.AICaller {
		t.Fatalf("forwarded AICaller = %+v, want it carried over", fwd.AICaller)
	}

	plain, _ := serveRequest(t, ext, common.Message{
		Version:        PROTOCOL_VERSION,
		IdempotencyKey: testIdem,
		Request: &common.RequestMessage{
			Org:    common.OrgAccessData{OID: automationTestOID, JWT: automationTestJWT, Ident: testIdent},
			Action: testAction,
			Data:   forged,
			Config: limacharlie.Dict{},
		},
	})
	if plain.AICaller != nil {
		t.Fatalf("a request the platform did not mark as AI carried AICaller %+v", plain.AICaller)
	}
}

// The extension manager and the Python SDK read these names off the wire, and the field is omitted when absent.
func TestRequestMessageAICallerWireName(t *testing.T) {
	b, err := json.Marshal(common.RequestMessage{AICaller: &common.AICaller{Agent: aiTestAgent, Session: "s1"}})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	ai, _ := m["ai_caller"].(map[string]interface{})
	if ai["agent"] != aiTestAgent || ai["session"] != "s1" {
		t.Fatalf("wire form = %s", b)
	}
	b, _ = json.Marshal(common.RequestMessage{})
	if strings.Contains(string(b), "ai_caller") {
		t.Fatalf("absent AICaller must be omitted, got %s", b)
	}
}
