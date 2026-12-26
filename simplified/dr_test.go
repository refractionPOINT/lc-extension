package simplified

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/refractionPOINT/go-limacharlie/limacharlie"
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
