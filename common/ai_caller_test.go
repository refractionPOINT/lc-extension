package common

import (
	"testing"

	"github.com/vmihailenco/msgpack/v5"
)

const (
	aiCallerTestAgent   = "triage"
	aiCallerTestSession = "sess-1"
)

// The extension manager signs and the SDKs read this block over MessagePack as well as JSON; a wrong tag
// would silently drop the AI attribution across that boundary.
func TestRequestMessageAICallerMsgpack(t *testing.T) {
	packed, err := msgpack.Marshal(RequestMessage{AICaller: &AICaller{Agent: aiCallerTestAgent, Session: aiCallerTestSession}})
	if err != nil {
		t.Fatal(err)
	}

	var raw map[string]interface{}
	if err := msgpack.Unmarshal(packed, &raw); err != nil {
		t.Fatal(err)
	}
	ai, ok := raw["ai_caller"].(map[string]interface{})
	if !ok || ai["agent"] != aiCallerTestAgent || ai["session"] != aiCallerTestSession {
		t.Fatalf("wire keys = %#v, want ai_caller{agent,session}", raw["ai_caller"])
	}

	var back RequestMessage
	if err := msgpack.Unmarshal(packed, &back); err != nil {
		t.Fatal(err)
	}
	if back.AICaller == nil || *back.AICaller != (AICaller{Agent: aiCallerTestAgent, Session: aiCallerTestSession}) {
		t.Fatalf("round trip = %+v", back.AICaller)
	}

	packed, err = msgpack.Marshal(RequestMessage{})
	if err != nil {
		t.Fatal(err)
	}
	raw = nil
	if err := msgpack.Unmarshal(packed, &raw); err != nil {
		t.Fatal(err)
	}
	if _, present := raw["ai_caller"]; present {
		t.Fatalf("nil AICaller must be omitted, got %#v", raw)
	}
}
