package simplified

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/refractionPOINT/go-limacharlie/limacharlie"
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

// Without usr_mtd, Hive keeps the stored one. It is sent only to add a tag of
// the ruleset, and then carries what the organization set, under the etag read.
func TestUpdateMutationKeepsWhatTheOrganizationSet(t *testing.T) {
	l := &RuleExtension{tag: "ext:ext-test"}
	for _, enabled := range []bool{true, false} {
		existing := limacharlie.HiveData{
			SysMtd: limacharlie.SysMtd{Etag: "etag-1"},
			UsrMtd: limacharlie.UsrMtd{Enabled: enabled, Tags: []string{"ext:ext-test", "vendor", "mine"}, Comment: "tuned by us", Expiry: 4102444800000},
		}
		if m := l.updateMutation(limacharlie.Dict{"a": 1}, []string{"vendor"}, existing); m.UsrMtd != nil || m.SysMtd != nil || m.Data["a"] != 1 {
			t.Errorf("metadata sent although no tag is missing: %+v", m)
		}

		m := l.updateMutation(limacharlie.Dict{"a": 1}, []string{"vendor", "added"}, existing)
		if m.UsrMtd == nil || m.SysMtd == nil || m.SysMtd.Etag != "etag-1" {
			t.Fatalf("the missing tag is not added under the etag read: %+v", m)
		}
		if m.UsrMtd.Enabled != enabled || m.UsrMtd.Comment != "tuned by us" || m.UsrMtd.Expiry != 4102444800000 {
			t.Errorf("the organization's metadata changed: %+v", m.UsrMtd)
		}
		tags := append([]string{}, m.UsrMtd.Tags...)
		sort.Strings(tags)
		if got := strings.Join(tags, ","); got != "added,ext:ext-test,mine,vendor" {
			t.Errorf("tags = %s", got)
		}
	}
}
