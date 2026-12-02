package server

import (
	"net/http"
	"testing"
)

func TestFolderTrail(t *testing.T) {
	ts := newTestServer(t)
	const alice, bob, carol = "alice@example.com", "bob@example.com", "carol@example.com"
	call(t, ts, bob, "GET", "/api/me", "") // so alice can share with bob
	call(t, ts, carol, "GET", "/api/me", "")

	code, body := call(t, ts, alice, "POST", "/api/folders", `{"name":"Reports"}`)
	top := createdID(t, code, body)
	code, body = call(t, ts, alice, "POST", "/api/folders", `{"name":"2026","parentId":"`+top+`"}`)
	mid := createdID(t, code, body)
	code, body = call(t, ts, alice, "POST", "/api/folders", `{"name":"Q3","parentId":"`+mid+`"}`)
	leaf := createdID(t, code, body)

	type trail struct {
		Trail []struct{ ID, Name, Role string }
		Own   bool
	}
	get := func(user, id string) trail {
		t.Helper()
		code, body := call(t, ts, user, "GET", "/api/folders/"+id, "")
		if code != http.StatusOK {
			t.Fatalf("trail of %s as %s: %d %s", id, user, code, body)
		}
		var tr trail
		mustJSON(t, body, &tr)
		return tr
	}
	names := func(tr trail) (s string) {
		for _, c := range tr.Trail {
			s += "/" + c.Name + ":" + c.Role
		}
		return s
	}

	if tr := get(alice, leaf); !tr.Own || names(tr) != "/Reports:owner/2026:owner/Q3:owner" || tr.Trail[2].ID != leaf {
		t.Fatalf("alice's trail = %+v", tr)
	}

	// Shared from the middle: bob's trail starts there, under Shared with me.
	if code, body := call(t, ts, alice, "PUT", "/api/folders/"+mid+"/acl", `{"email":"`+bob+`","role":"editor"}`); code != http.StatusNoContent {
		t.Fatalf("share: %d %s", code, body)
	}
	if tr := get(bob, leaf); tr.Own || names(tr) != "/2026:editor/Q3:editor" {
		t.Fatalf("bob's trail = %+v", tr)
	}

	// Carol can't see it at all; nor can anyone see an id that isn't one.
	for _, c := range []struct{ user, id string }{{carol, leaf}, {alice, "nope"}, {alice, "00000000-0000-0000-0000-000000000000"}} {
		if code, _ := call(t, ts, c.user, "GET", "/api/folders/"+c.id, ""); code != http.StatusNotFound {
			t.Fatalf("trail of %s as %s: %d, want 404", c.id, c.user, code)
		}
	}
}
