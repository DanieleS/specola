package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danieles/specola/internal/config"
	"github.com/danieles/specola/internal/store"
	"github.com/danieles/specola/internal/testdb"
)

func TestLocales(t *testing.T) {
	ts := newTestServer(t)
	if code, body := call(t, ts, "", "GET", "/locales/index.json", ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Fatalf("index without a dir: %d %s", code, body)
	}
	if code, _ := call(t, ts, "", "GET", "/locales/de.json", ""); code != http.StatusNotFound {
		t.Fatalf("a language without a dir: %d", code)
	}
}

func TestLocalesDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "de.json"), []byte(`{"nav.mine":"Meine Seiten"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "xx.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	cfg := &config.Config{AppBaseURL: "http://test", TrustedUserHeader: userHeader, LocalesDir: dir}
	ts := httptest.NewServer(New(cfg, store.New(testdb.New(t)), nil, nil))
	t.Cleanup(ts.Close)
	if code, body := call(t, ts, "", "GET", "/locales/index.json", ""); code != http.StatusOK || !strings.Contains(body, `"de"`) || strings.Contains(body, "notes") {
		t.Fatalf("index: %d %s", code, body)
	}
	if code, body := call(t, ts, "", "GET", "/locales/de.json", ""); code != http.StatusOK || !strings.Contains(body, "Meine Seiten") {
		t.Fatalf("de: %d %s", code, body)
	}
	if code, _ := call(t, ts, "", "GET", "/locales/xx.json", ""); code != http.StatusInternalServerError {
		t.Fatalf("not strings: %d", code)
	}
	for _, bad := range []string{"..%2Fetc.json", "de.txt", "notes.txt"} {
		if code, _ := call(t, ts, "", "GET", "/locales/"+bad, ""); code != http.StatusNotFound {
			t.Fatalf("%s: %d", bad, code)
		}
	}
}
