package common

// An Action name to ask the Extension to perform.
type RequestAction = string

// List of Parameters expected per Action.
type RequestSchemas = map[RequestAction]RequestSchema

// A human friendly label for something.
type Label = string

// messages for response status copy
type StatusMessages struct {
	InProgressMessage string `json:"in_progress,omitempty" msgpack:"in_progress,omitempty"`
	SuccessMessage    string `json:"success,omitempty" msgpack:"success,omitempty"`
	ErrorMessage      string `json:"error,omitempty" msgpack:"error,omitempty"`
}

// Shema of expected Parameters for a specific request Action.
type RequestSchema struct {
	IsDefaultRequest bool           `json:"is_default,omitempty" msgpack:"is_default,omitempty"` // Is the default Request when displaying the state of the Extension.
	Label            Label          `json:"label,omitempty" msgpack:"label,omitempty"`           // (optional) Human friendly name for the request
	IsUserFacing     bool           `json:"is_user_facing" msgpack:"is_user_facing"`             // Is this Action expected to be performed by a human, or is it for automation.
	ShortDescription string         `json:"short_description" msgpack:"short_description"`       // Short description of what this Action does.
	LongDescription  string         `json:"long_description" msgpack:"long_description"`         // Longer version of the Short Description.
	Messages         StatusMessages `json:"messages,omitempty" msgpack:"messages,omitempty"`     // (optional) Customizable text to inform the user
	IsImpersonated   bool           `json:"is_impersonated" msgpack:"is_impersonated"`           // If true, this action requires a JWT token from a user that it will use to impersonate.
	// AllowAutomation only has a meaning together with IsImpersonated. An impersonated action normally
	// refuses a request that carries no user JWT, which is every request from a D&R rule. With this set,
	// the extension manager also accepts a request that comes from a D&R rule of the organization (a
	// verified in-cluster origin, never a caller-supplied field): the action then runs with the
	// extension's own credential, and the request carries the rule's name in RequestMessage.AutomationRule.
	// A request from a person or an API key is unaffected: it still has to bring the JWT it acts with.
	AllowAutomation bool `json:"allow_automation,omitempty" msgpack:"allow_automation,omitempty"`
	// IsFleet marks an action that answers a FleetRequestMessage: one read
	// about several organizations at once. LimaCharlie sends a fleet request
	// only for an action declared this way, and refuses an ordinary
	// single-organization request for it, so a fleet action is reachable only
	// through the fleet path. It should not be user facing (IsUserFacing
	// false): it has no single organization to show in. Internal to
	// LimaCharlie for now, like FleetRequestMessage.
	IsFleet bool `json:"fleet,omitempty" msgpack:"fleet,omitempty"`
	// IsReadOnly says that this Action changes nothing, in LimaCharlie or in any
	// other system, so that running it twice is the same as running it once.
	// Automation may then send it again when no answer came. Leave it out for an
	// action that writes in some cases only: without it, an action is taken as one
	// that writes.
	IsReadOnly           bool          `json:"is_read_only,omitempty" msgpack:"is_read_only,omitempty"`
	ParameterDefinitions SchemaObject  `json:"parameters" msgpack:"parameters"` // List of Parameter Names and their definition.
	ResponseDefinition   *SchemaObject `json:"response" msgpack:"response"`     // Schema of the expected Response.
}

// Strongly typed list of Parameter Data Types.
type SchemaDataType = string

var SchemaDataTypes = struct {
	String      string
	Integer     string
	Boolean     string
	Enum        string
	ComplexEnum string
	Secret      string

	SensorID       string
	OrgID          string
	Platform       string
	Architecture   string
	SensorSelector string
	EventName      string

	Tag string

	Duration string
	Time     string

	URL    string
	Domain string

	Text         string
	JSON         string
	YAML         string
	Code         string
	YaraRule     string
	YaraRuleName string

	Object string
	Record string
}{
	String:      "string",
	Integer:     "integer",
	Boolean:     "bool",
	Enum:        "enum",
	ComplexEnum: "complex_enum",
	Secret:      "secret",

	SensorID:       "sid",
	OrgID:          "oid",
	Platform:       "platform",
	Architecture:   "architecture",
	SensorSelector: "sensor_selector",
	EventName:      "event_name",

	Tag: "tag",

	Duration: "duration", // milliseconds
	Time:     "time",     // milliseconds epoch

	URL:    "url",
	Domain: "domain",

	Text: "text",
	JSON: "json",
	YAML: "yaml",
	Code: "code",

	YaraRule:     "yara_rule",
	YaraRuleName: "yara_rule_name",

	Object: "object",
	Record: "record",
}

// Examples of full schemas for something like a Yara Scanning Extension:
// {
// 	"scan": {
// 		"is_user_facing": true,
// 		"short_description": "scan a sensor",
// 		"long_description": "actively scan a sensor with a specified yara signature",
// 		"parameters": {
// 			"sensor": {
// 				"is_required": false,
// 				"data_type": "sensor_selector",
// 				"default_value": "*",
// 				"display_index": 0,
// 			},
// 			"signature_names": {
// 				"is_required": true,
// 				"is_list": true,
// 				"data_type": "string",
// 				"display_index": 1,
// 			},
// 			"time_to_live": {
// 				"is_required": false,
// 				"data_type": "duration",
// 				"default_value": 3600000,
// 				"display_index": 2,
// 			}
// 		},
// 	},
// 	"log_detection": {
// 		"is_user_facing": false,
// 		"short_description": "report a detection from scan",
// 		"long_description": "report all relevant detections found during a previous scan",
// 		"parameters": {
// 			"sensor": {
// 				"is_required": true,
// 				"data_type": "sid",
// 			},
// 			"detection": {
// 				"is_required": true,
// 				"data_type": "json",
// 			},
// 		},
// 	},
// }
