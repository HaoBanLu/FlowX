package business

import (
	"encoding/json"
	"testing"
)

func TestDestinationInputNormalizesMissingRules(t *testing.T) {
	for _, body := range []string{
		`{"name":"a","target_url":"https://example.com","weight":1}`,
		`{"name":"a","target_url":"https://example.com","weight":1,"geo_rules":null,"device_rules":null}`,
	} {
		var in destinationInput
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		in.normalizeRules()
		if in.GeoRules == nil || in.DeviceRules == nil {
			t.Fatalf("%s: rules not normalized", body)
		}
	}
}

func TestDestinationInputKeepsProvidedRules(t *testing.T) {
	in := destinationInput{GeoRules: map[string]any{"include": []any{"US"}}}
	in.normalizeRules()
	if _, ok := in.GeoRules["include"]; !ok {
		t.Fatal("provided geo rules were dropped")
	}
}
