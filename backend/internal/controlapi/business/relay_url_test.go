package business

import "testing"

func TestPublicLinkURLOmitsDefaultPorts(t *testing.T) {
	if got := publicLinkURL("a.example.com", 443, "/fx/abc", true); got != "https://a.example.com/fx/abc" {
		t.Fatal(got)
	}
	if got := publicLinkURL("localhost", 8088, "/fx/abc", false); got != "http://localhost:8088/fx/abc" {
		t.Fatal(got)
	}
}

func TestValidEntryHost(t *testing.T) {
	t.Setenv("FLOWX_ENV", "development")
	if !validEntryHost("localhost") || !validEntryHost("entry.example.com") {
		t.Fatal("expected valid hosts")
	}
	if validEntryHost("bad_host") || validEntryHost("-x.com") {
		t.Fatal("expected invalid hosts")
	}
}
