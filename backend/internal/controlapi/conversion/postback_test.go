package conversion

import (
	"context"
	"testing"
)

func TestPostbackTemplate(t *testing.T) {
	if !validTemplate("https://example.com/p?click={click_id}&order={order_id}") {
		t.Fatal("valid rejected")
	}
	if validTemplate("http://127.0.0.1/{click_id}") {
		t.Fatal("unsafe accepted")
	}
	if _, err := publicClient(context.Background(), "https://127.0.0.1/x"); err == nil {
		t.Fatal("private destination accepted")
	}
}
