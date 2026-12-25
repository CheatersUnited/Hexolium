package nucleus

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestCatalogIsCachedAndOnlySentOnce(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("If-None-Match") == `"one"` {
			writer.WriteHeader(http.StatusNotModified)
			return
		}

		writer.Header().Set("ETag", `"one"`)
		writer.Write([]byte(`{"packs":[{"id":"pack"}]}`))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "nested", "catalog.json")
	client, err := New(server.URL, path)
	if err != nil {
		t.Fatal(err)
	}

	if received, changed, err := client.Fetch(t.Context()); err != nil || !changed || len(received.Packs) != 1 {
		t.Fatalf("got %+v, %v, %v", received, changed, err)
	}

	restarted, _ := New(server.URL, path)
	if cached, ok := restarted.Cached(); !ok || cached.Packs[0].ID != "pack" {
		t.Fatalf("catalog was not cached: %+v", cached)
	}

	if _, changed, err := restarted.Fetch(t.Context()); err != nil || changed {
		t.Fatalf("catalog was sent again: %v", err)
	}

	other, _ := New("https://other.example", path)
	if _, ok := other.Cached(); ok {
		t.Fatal("the cache of another server was used")
	}
}

func TestServersNeedEncryption(t *testing.T) {
	for _, address := range []string{"", "http://nucleus.example", "file:///etc", "nucleus.example"} {
		if _, err := New(address, ""); err == nil {
			t.Errorf("%q was accepted", address)
		}
	}
}
