package server

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// A backend's dependencies (docs/page-backends.md, "Dependencies") are
// installed when its version is published: the commit asks the runner and
// says how it went; a version without dependencies asks nothing.
func TestCommitPreparesDependencies(t *testing.T) {
	fr := newFakeRunner(t)
	ts, _, _ := newBackendTestServer(t, fr)

	withDeps := files{}
	for k, v := range backendBundle {
		withDeps[k] = v
	}
	withDeps[".specola/backend.json"] = `{"version":1,"dependencies":{"better-sqlite3":"12.4.1"}}`

	path := mintBundle(t, ts, "alice", `{"kind":"new","title":"Notes"}`)
	if code, body := send(t, ts, "POST", path+"/manifest", []byte(withDeps.manifest("1.0.0"))); code != http.StatusOK {
		t.Fatalf("manifest: %d %s", code, body)
	}
	for _, c := range withDeps {
		send(t, ts, "PUT", path+"/blobs/"+sum(c), []byte(c))
	}
	code, body := send(t, ts, "POST", path+"/commit", nil)
	if code != http.StatusCreated {
		t.Fatalf("commit: %d %s", code, body)
	}
	var r struct {
		ID           string
		Version      int
		Dependencies struct {
			Status       string
			Dependencies map[string]string
			Platform     string
		}
	}
	mustJSON(t, body, &r)
	if r.Dependencies.Status != "ready" || r.Dependencies.Dependencies["better-sqlite3"] != "12.4.1" || r.Dependencies.Platform != "linux-x64-glibc" {
		t.Fatalf("commit dependencies = %+v (%s)", r.Dependencies, body)
	}
	fr.mu.Lock()
	calls := append([]prepareCall(nil), fr.prepares...)
	fr.mu.Unlock()
	if len(calls) != 1 {
		t.Fatalf("prepares = %+v", calls)
	}
	c := calls[0]
	if c.Page.ID != r.ID || c.Page.Version != 1 || c.Page.Title != "Notes" || c.VersionID == "" || len(c.CodeHash) != 64 {
		t.Fatalf("prepare = %+v", c)
	}
	if c.Wait != strconv.FormatInt(commitPrepareWait.Milliseconds(), 10) {
		t.Fatalf("wait = %s", c.Wait)
	}

	// The runner says it is still installing, or failed: the commit says so.
	fr.mu.Lock()
	fr.prepared = `{"status":"failed","message":"Installing the backend's dependencies failed (exit 1)"}`
	fr.mu.Unlock()
	_, v := publishBundle(t, ts, mintBundle(t, ts, "alice", `{"kind":"version","id":"`+r.ID+`"}`), withDeps, `{"note":"again"}`)
	if v != 2 {
		t.Fatalf("version %d", v)
	}

	// Restoring a version installs its dependencies again, without waiting.
	if code, body := call(t, ts, "alice", "POST", "/api/pages/"+r.ID+"/versions", `{"restoreFrom":1}`); code != http.StatusCreated {
		t.Fatalf("restore: %d %s", code, body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		fr.mu.Lock()
		n := len(fr.prepares)
		last := fr.prepares[n-1]
		fr.mu.Unlock()
		if n == 3 {
			if last.Page.Version != 3 || last.Wait != "0" {
				t.Fatalf("restore prepare = %+v", last)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("prepares after the restore: %d", n)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Without dependencies, nothing is asked and the commit says nothing.
	_, body = publishBundleBody(t, ts, mintBundle(t, ts, "alice", `{"kind":"new","title":"Plain"}`), backendBundle)
	var plain map[string]any
	mustJSON(t, body, &plain)
	if _, ok := plain["dependencies"]; ok {
		t.Fatalf("commit without dependencies: %s", body)
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if len(fr.prepares) != 3 {
		t.Fatalf("prepares = %d", len(fr.prepares))
	}
}

// publishBundleBody publishes f through the grant at path and returns the
// commit's status and body.
func publishBundleBody(t *testing.T, ts *httptest.Server, path string, f files) (int, string) {
	t.Helper()
	send(t, ts, "POST", path+"/manifest", []byte(f.manifest("1.0.0")))
	for _, c := range f {
		send(t, ts, "PUT", path+"/blobs/"+sum(c), []byte(c))
	}
	return send(t, ts, "POST", path+"/commit", nil)
}
