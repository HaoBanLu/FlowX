package optimizer

import "testing"

func TestSuggestProfitableGetsMore(t *testing.T) {
	r := Suggest([]Candidate{{ID: "good", Clicks: 1000, Conversions: 100, Revenue: 1000, Cost: 100}, {ID: "bad", Clicks: 1000, Conversions: 10, Revenue: 50, Cost: 40}}, Config{ExplorationPercent: 10, MinSample: 100, MaxPercent: 90})
	if r.Weights["good"] <= r.Weights["bad"] || r.Weights["good"]+r.Weights["bad"] != 100 {
		t.Fatalf("%v", r.Weights)
	}
}
func TestLockedAndBoundedChange(t *testing.T) {
	w := 40
	r := Suggest([]Candidate{{ID: "locked", LockedWeight: &w}, {ID: "a", Clicks: 100, Conversions: 10, Revenue: 20}, {ID: "b", Clicks: 100, Conversions: 1, Revenue: 2}}, Config{MinSample: 10, MaxPercent: 100, MaxChangePercent: 5, Previous: map[string]int{"a": 30, "b": 30}})
	if r.Weights["locked"] != 40 || r.Weights["a"]+r.Weights["b"] != 60 {
		t.Fatalf("%v", r.Weights)
	}
}
