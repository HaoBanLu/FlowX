package routing

import "testing"

func TestEvaluateConditionsAndWaterfall(t *testing.T) {
	r := RuleSet{Streams: []Stream{{Name: "cn-mobile", Selector: "waterfall", Conditions: []Condition{{Field: "country", Operator: "eq", Values: []string{"CN"}}}, Destinations: []Destination{{ID: "bad", URL: "https://bad", Enabled: false, Healthy: true}, {ID: "good", URL: "https://ok", Enabled: true, Healthy: true}}}}}
	if err := Validate(r); err != nil {
		t.Fatal(err)
	}
	d := Evaluate(r, Context{Country: "cn"}, 0)
	if d.Destination == nil || d.Destination.ID != "good" {
		t.Fatalf("unexpected: %#v", d)
	}
	if len(d.Rejected) != 1 {
		t.Fatal("missing explanation")
	}
}

func FuzzEvaluateNeverReturnsIneligible(f *testing.F) {
	f.Add("subject", uint64(1))
	f.Fuzz(func(t *testing.T, subject string, seq uint64) {
		r := RuleSet{Streams: []Stream{{Selector: "weighted", Destinations: []Destination{{ID: "a", URL: "https://a", Weight: 1, Enabled: true, Healthy: true}, {ID: "disabled", URL: "https://b", Weight: 999, Enabled: false, Healthy: true}}}}}
		d := Evaluate(r, Context{SubjectID: subject}, seq)
		if d.Destination == nil || d.Destination.ID != "a" {
			t.Fatalf("ineligible selected: %#v", d)
		}
	})
}
func BenchmarkEvaluateWeighted(b *testing.B) {
	r := RuleSet{Streams: []Stream{{Selector: "weighted", Destinations: []Destination{{ID: "a", URL: "https://a", Weight: 30, Enabled: true, Healthy: true}, {ID: "b", URL: "https://b", Weight: 70, Enabled: true, Healthy: true}}}}}
	ctx := Context{SubjectID: "benchmark"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Evaluate(r, ctx, uint64(i))
	}
}
func TestWeightedDeterministic(t *testing.T) {
	r := RuleSet{Streams: []Stream{{
		Selector: "weighted",
		Destinations: []Destination{
			{ID: "a", URL: "https://a", Weight: 1, Enabled: true, Healthy: true},
			{ID: "b", URL: "https://b", Weight: 3, Enabled: true, Healthy: true},
		},
	}}}
	a := Evaluate(r, Context{SubjectID: "x"}, 2)
	b := Evaluate(r, Context{SubjectID: "x"}, 2)
	if a.Destination.ID != b.Destination.ID {
		t.Fatal("not deterministic")
	}
}
func TestInvalidRule(t *testing.T) {
	if Validate(RuleSet{Streams: []Stream{{Selector: "magic"}}}) == nil {
		t.Fatal("expected error")
	}
}
