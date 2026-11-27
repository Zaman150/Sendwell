package instancesettings

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSendwellSectionsDefaultOnForADocumentWrittenBeforeThem(t *testing.T) {
	doc := Defaults()
	if err := json.Unmarshal([]byte(`{"invitations":{"links_enabled":false,"ttl_hours":24}}`), &doc); err != nil {
		t.Fatal(err)
	}
	doc.Normalize()
	if !doc.NewMailboxRamp.Enabled || !reflect.DeepEqual(doc.NewMailboxRamp.Steps, []int{5, 10, 20, 30}) || doc.NewMailboxRamp.StepDays != 7 {
		t.Fatalf("schedule = %+v", doc.NewMailboxRamp)
	}
	g := doc.WarmupPoolGate
	if !g.Enabled || g.MinMailboxes != 30 || g.MinWorkspaces != 3 || g.MinDomains != 5 || !g.RequireGoogleAndMicrosoft {
		t.Fatalf("gate = %+v", g)
	}
}

func TestNewMailboxRampNormalizeKeepsTheScheduleRising(t *testing.T) {
	r := NewMailboxRamp{Enabled: true, Steps: []int{10, 0, 4, 99999}, StepDays: 90}
	r.Normalize()
	if !reflect.DeepEqual(r.Steps, []int{10, 10, 10, 5000}) || r.StepDays != NewMailboxRampStepDaysMax {
		t.Fatalf("normalized = %+v", r)
	}
	empty := NewMailboxRamp{Enabled: true}
	empty.Normalize()
	if len(empty.Steps) != 4 || empty.StepDays != 7 {
		t.Fatalf("empty schedule = %+v", empty)
	}
}

func TestWarmupPoolGateNormalizeNeverMeansNoMinimum(t *testing.T) {
	g := WarmupPoolGate{Enabled: true, MinMailboxes: -1, MinWorkspaces: 0, MinDomains: 5000}
	g.Normalize()
	if g.MinMailboxes != 30 || g.MinWorkspaces != 3 || g.MinDomains != PoolGateMinMax {
		t.Fatalf("gate = %+v", g)
	}
	one := WarmupPoolGate{MinMailboxes: 1}
	one.Normalize()
	if one.MinMailboxes != 2 {
		t.Fatalf("a pool of one is not a pool: %d", one.MinMailboxes)
	}
}

func TestSendwellPatchChangesOnlyWhatItNames(t *testing.T) {
	var p Patch
	if err := json.Unmarshal([]byte(`{"warmup_pool_gate":{"min_mailboxes":12},"new_mailbox_ramp":{"steps":[3,6]}}`), &p); err != nil {
		t.Fatal(err)
	}
	doc := p.Apply(Defaults())
	doc.Normalize()
	if doc.WarmupPoolGate.MinMailboxes != 12 || doc.WarmupPoolGate.MinDomains != 5 || !doc.WarmupPoolGate.Enabled {
		t.Fatalf("gate = %+v", doc.WarmupPoolGate)
	}
	if !reflect.DeepEqual(doc.NewMailboxRamp.Steps, []int{3, 6}) || doc.NewMailboxRamp.StepDays != 7 || !doc.NewMailboxRamp.Enabled {
		t.Fatalf("schedule = %+v", doc.NewMailboxRamp)
	}
	if doc.Invitations != Defaults().Invitations {
		t.Fatal("a Sendwell patch touched another section")
	}
	off := Patch{}
	if err := json.Unmarshal([]byte(`{"new_mailbox_ramp":{"enabled":false}}`), &off); err != nil {
		t.Fatal(err)
	}
	if got := off.Apply(Defaults()).NewMailboxRamp.Policy(); got.Enabled {
		t.Fatal("switching the schedule off did not apply")
	}
}
