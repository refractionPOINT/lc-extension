package common

import "github.com/refractionPOINT/go-limacharlie/limacharlie"

// Root of LC webhooks implementing the Extension protocol.
type Message struct {
	// Header always specified.
	Version        uint64 `json:"version" msgpack:"version"`
	IdempotencyKey string `json:"idempotency_key" msgpack:"idempotency_key"`

	// One of the following will be specified.
	HeartBeat        *HeartBeatMessage        `json:"heartbeat,omitempty" msgpack:"heartbeat,omitempty"`
	ErrorReport      *ErrorReportMessage      `json:"error_report,omitempty" msgpack:"error_report,omitempty"`
	ConfigValidation *ConfigValidationMessage `json:"conf_validation,omitempty" msgpack:"conf_validation,omitempty"`
	SchemaRequest    *SchemaRequestMessage    `json:"schema_request,omitempty" msgpack:"schema_request,omitempty"`
	Request          *RequestMessage          `json:"request,omitempty" msgpack:"request,omitempty"`
	Event            *EventMessage            `json:"event,omitempty" msgpack:"event,omitempty"`
	FleetRequest     *FleetRequestMessage     `json:"fleet_request,omitempty" msgpack:"fleet_request,omitempty"`
}

// Recurring messages used by LimaCharlie to see if an Extension is still available.
type (
	HeartBeatMessage  struct{}
	HeartBeatResponse struct{}
)

// Message indicating an error LimaCharlie encountered.
type ErrorReportMessage struct {
	Error string `json:"error" msgpack:"error"`
	Oid   string `json:"oid,omitempty" msgpack:"oid,omitempty"`
}

// A request to check the validity of an update Extension configuration for an Org.
type ConfigValidationMessage struct {
	Org    OrgAccessData    `json:"org" msgpack:"org"`
	Config limacharlie.Dict `json:"conf" msgpack:"conf"`
}

type ConfigValidationResponse struct{}

// View configuration for the UI display and optional tabs
type View struct {
	Name            string   `json:"name" msgpack:"name"`
	LayoutType      string   `json:"layout_type" msgpack:"layout_type"`
	DefaultRequests []string `json:"default_requests" msgpack:"default_requests"`
}

// A request to get the schema required by the Extension for its configuration and requests.
type (
	SchemaRequestMessage  struct{}
	SchemaRequestResponse struct {
		Views          []View         `json:"views,omitempty" msgpack:"views,omitempty"`
		Config         SchemaObject   `json:"config_schema" msgpack:"config_schema"`
		Request        RequestSchemas `json:"request_schema" msgpack:"request_schema"`
		RequiredEvents []EventName    `json:"required_events" msgpack:"required_events"`
	}
)

// A set of org credentials the Extension can use.
type OrgAccessData struct {
	OID   string `json:"oid" msgpack:"oid"`
	JWT   string `json:"jwt" msgpack:"jwt"`
	Ident string `json:"ident" msgpack:"ident"`
}

type ActionName = string

// An action request for the Extension.
type RequestMessage struct {
	Org             OrgAccessData            `json:"org" msgpack:"org"`
	Action          ActionName               `json:"action" msgpack:"action"`
	Data            limacharlie.Dict         `json:"data" msgpack:"data"`
	Config          limacharlie.Dict         `json:"config" msgpack:"config"`
	ResourceState   map[string]ResourceState `json:"resource_state" msgpack:"resource_state"`
	InvestigationID string                   `json:"inv_id" msgpack:"inv_id"`
	// ACL is set by the platform (never by the user) and describes what the
	// initiator of the request may access with respect to resource ACLs.
	// It is absent when the sending LimaCharlie extension manager predates
	// resource ACLs; see ACLView for how the SDK treats that case.
	ACL *ACL `json:"acl,omitempty" msgpack:"acl,omitempty"`
	// AutomationRule is set by the platform (never by the user) when the request was issued by a D&R
	// rule of the organization and the action is one that allows automation (RequestSchema.AllowAutomation).
	// It is the rule's name as the D&R engine reported it, without the "DR:" prefix. When it is set, the
	// credential in Org.JWT is the extension's own; when it is empty on an impersonated action, Org.JWT is
	// the caller's.
	AutomationRule string `json:"automation_rule,omitempty" msgpack:"automation_rule,omitempty"`
	// AICaller is set by the platform (never by the user) when the credential the request acts as was minted
	// for an AI session (jwt-generation verified the session's identity token). Absent otherwise, and always
	// absent on a request issued by a D&R rule (AutomationRule). Like ACL and AutomationRule it travels in
	// the signed envelope, never in Data, which is user-controlled.
	AICaller *AICaller `json:"ai_caller,omitempty" msgpack:"ai_caller,omitempty"`
}

// AICaller identifies the AI session a request was made on behalf of.
type AICaller struct {
	// Agent is the ai_agent record name the session was started for ("" if none).
	Agent string `json:"agent" msgpack:"agent"`
	// Session is the AI session id.
	Session string `json:"session" msgpack:"session"`
}

// MaxFleetRequestOIDs is the most organizations one FleetRequestMessage names.
// LimaCharlie never sends more; a caller with more organizations splits them
// over several requests.
const MaxFleetRequestOIDs = 1000

// A read about several organizations at once, for a view that spans tenants.
//
// LimaCharlie sends it only for an action whose RequestSchema sets IsFleet, and
// only after it has decided that the person or key asking may see every
// organization in OIDs: the list is authoritative and the Extension does not
// check it again. The message is signed like every other message, and it
// carries no organization credentials, no configuration and no ACL block. The
// Extension answers it from its own store only. It never calls LimaCharlie on
// behalf of the organizations it names, and it answers nothing about an
// organization that is not in OIDs.
//
// An organization the Extension knows nothing about (one that is not
// subscribed) is left out of the answer, never an error: the caller reads its
// absence as "not subscribed".
//
// This message is internal to LimaCharlie for now: the public API does not
// expose it and its shape may still change.
type FleetRequestMessage struct {
	Action ActionName `json:"action" msgpack:"action"`
	// OIDs are the organizations the read covers: at least one and at most
	// MaxFleetRequestOIDs, each a lowercase UUID, without duplicates, sorted
	// ascending.
	OIDs []string `json:"oids" msgpack:"oids"`
	// Data holds the action's parameters, as for a RequestMessage.
	Data limacharlie.Dict `json:"data" msgpack:"data"`
	// Ident is who asked (a user or API key identity), for the Extension's
	// audit log only. It is never an authorization input: the platform has
	// already authorized every organization in OIDs.
	Ident string `json:"ident,omitempty" msgpack:"ident,omitempty"`
}

type ResourceState struct {
	LastModified int64 `json:"last_mod" msgpack:"last_mod"`
}

// Used to indicate the Extension wants to be called again in a given amount of
// time in order to continue whatever it's doing.
type ContinuationRequest struct {
	InDelaySeconds uint64           `json:"in_delay_sec" msgpack:"in_delay_sec"`
	Action         ActionName       `json:"action" msgpack:"action"`
	State          limacharlie.Dict `json:"state" msgpack:"state"`
}

// Events are generated by LimaCharlie and cannot be reproduced by users.
type EventMessage struct {
	Org       OrgAccessData    `json:"org" msgpack:"org"`
	EventName EventName        `json:"event_name" msgpack:"event_name"`
	Data      limacharlie.Dict `json:"data" msgpack:"data"`
	Config    limacharlie.Dict `json:"config" msgpack:"config"`
}

// Format of responses from an Extension webhook.
type Response struct {
	Error     string `json:"error" msgpack:"error"`
	Retriable *bool  `json:"retriable,omitempty" msgpack:"retriable,omitempty"` // True if this error is retriable. This only applies to Responses where Error field is set. If not provided, every Response with Error set is considered to be retriable.
	// NotApplied is true if the request failed and is certain to have changed
	// nothing, for example because a parameter was refused before anything was
	// sent. This only applies to Responses to a request where Error is set. Leave
	// it out when a part may have been done, or when another system did not
	// answer. Not the same as Retriable, which says if another attempt can help.
	//
	// The SDK never sets it. LimaCharlie gives a caller that sends its request
	// once a different error code for it, so do not add it to an Extension whose
	// callers already read the error code, until those callers know the new one.
	NotApplied        bool                  `json:"not_applied,omitempty" msgpack:"not_applied,omitempty"`
	Version           uint64                `json:"version" msgpack:"version"`
	Data              interface{}           `json:"data,omitempty" msgpack:"data,omitempty"`
	SensorStateChange *SensorUpdate         `json:"ssc,omitempty" msgpack:"ssc,omitempty"` // For internal use only.
	Continuations     []ContinuationRequest `json:"continuations,omitempty" msgpack:"continuations,omitempty"`
	Metrics           *MetricReport         `json:"metrics,omitempty" msgpack:"metrics,omitempty"`
}

// Retriable returns true if Reiable field is either not provided (nil) or explicitly set to true.
// This is needed for backward compatibility reasons - for now, we want to retry every request
// which either has Retriable set to true or does not have this field set at all.
func (r *Response) IsRetriable() bool {
	if r.Retriable == nil {
		return true
	}
	return *r.Retriable
}

type EventName = string

// For internal use only.
type SensorUpdate struct {
	SID         string           `json:"sid" msgpack:"sid"`
	CollectorID uint32           `json:"collector_id" msgpack:"collector_id"`
	UpdateTS    uint64           `json:"update_ts" msgpack:"update_ts"`
	Data        limacharlie.Dict `json:"data" msgpack:"data"`
}

// Known event types.
var EventTypes = struct {
	Subscribe   EventName
	Unsubscribe EventName
	// Update is sent about once a day to every subscribed org. Use it for
	// daily maintenance, such as upgrading resources the extension installed.
	Update EventName
	// ConfigChanged is sent a few seconds after an org's config of the
	// extension is saved or deleted, with the new config in
	// EventCallbackParams.Conf (empty after a delete). Data holds "op" ("set",
	// "set_mtd", "del" or "expired"), which describes the change and not the
	// attached config, and "ts" (milliseconds), the time of the change. Only
	// an extension with a handler for it receives it. Events can arrive out
	// of order, and each change gets at most one event: keep the config of the
	// next request, or the next Update, as the fallback.
	ConfigChanged EventName
}{
	Subscribe:     "subscribe",
	Unsubscribe:   "unsubscribe",
	Update:        "update",
	ConfigChanged: "config_changed",
}
