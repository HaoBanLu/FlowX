package business

import "testing"

func TestValidateTargetRejectsPrivateNetwork(t *testing.T) {
	bad := []string{"http://example.com", "https://127.0.0.1/x", "https://10.0.0.1", "https://localhost/x", "https://user:pass@example.com"}
	for _, raw := range bad {
		if validateTarget(raw) {
			t.Errorf("accepted unsafe URL %q", raw)
		}
	}
	if !validateTarget("https://example.com/landing") {
		t.Fatal("rejected valid public HTTPS URL")
	}
}
