package server

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

type extrasItem struct {
	ID          string
	Kind        string
	Name        string
	Role        string
	People      int
	PeopleNames []string
	Public      bool
	LinkViews   int64
	Owner       string
	Thumb       string
}

func findItem(t *testing.T, items []extrasItem, id string) extrasItem {
	t.Helper()
	for _, it := range items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("item %s not listed in %+v", id, items)
	return extrasItem{}
}

// The gallery tells owners who else sees an item (directly or through a
// folder above it) and whether a public link shows it, and tells the others
// whose it is.
func TestListingExtras(t *testing.T) {
	ts := newTestServer(t)
	const alice, bob, carol = "alice@example.com", "bob@example.com", "carol@example.com"
	call(t, ts, bob, "GET", "/api/me", "")
	call(t, ts, carol, "GET", "/api/me", "")

	code, body := call(t, ts, alice, "POST", "/api/folders", `{"name":"Trips"}`)
	folder := createdID(t, code, body)
	code, body = call(t, ts, alice, "POST", "/api/pages", `{"name":"Salento","html":"<p>sea</p>","folderId":"`+folder+`"}`)
	inside := createdID(t, code, body)
	code, body = call(t, ts, alice, "POST", "/api/pages", `{"name":"Alone","html":"<p>me</p>"}`)
	alone := createdID(t, code, body)

	share := func(kind, id, who, role string) {
		t.Helper()
		if code, body := call(t, ts, alice, "PUT", "/api/"+kind+"/"+id+"/acl", `{"email":"`+who+`","role":"`+role+`"}`); code != http.StatusNoContent {
			t.Fatalf("share: %d %s", code, body)
		}
	}
	share("folders", folder, bob, "viewer")
	share("pages", inside, carol, "editor")
	share("pages", inside, bob, "editor") // nearer than the folder's: bob counted once
	if code, body := call(t, ts, alice, "POST", "/api/pages/"+alone+"/links", `{"label":"x"}`); code != http.StatusCreated {
		t.Fatalf("link: %d %s", code, body)
	}

	list := func(user, path string) []extrasItem {
		t.Helper()
		code, body := call(t, ts, user, "GET", path, "")
		if code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, code, body)
		}
		var items []extrasItem
		mustJSON(t, body, &items)
		return items
	}

	root := list(alice, "/api/tree")
	if f := findItem(t, root, folder); f.People != 1 || len(f.PeopleNames) != 1 || f.PeopleNames[0] != "bob" || f.Owner != "" {
		t.Fatalf("folder = %+v", f)
	}
	if p := findItem(t, root, alone); !p.Public || p.People != 0 {
		t.Fatalf("page with a link = %+v", p)
	}
	if p := findItem(t, list(alice, "/api/tree?parent="+folder), inside); p.People != 2 || p.Public {
		t.Fatalf("page in the shared folder = %+v", p)
	}

	// Bob sees whose it is, and nothing of who else sees it.
	if p := findItem(t, list(bob, "/api/tree?parent="+folder), inside); p.Owner != "alice" || p.People != 0 || p.PeopleNames != nil {
		t.Fatalf("bob's view = %+v", p)
	}

	// The share dialog's "through a folder" list.
	code, body = call(t, ts, alice, "GET", "/api/pages/"+inside+"/acl/inherited", "")
	if code != http.StatusOK || !strings.Contains(body, `"folderName":"Trips"`) || !strings.Contains(body, bob) {
		t.Fatalf("inherited: %d %s", code, body)
	}
	if code, _ := call(t, ts, bob, "GET", "/api/pages/"+inside+"/acl/inherited", ""); code != http.StatusForbidden {
		t.Fatalf("inherited as an editor: %d, want 403", code)
	}

	// The viewer's page meta says the same.
	code, body = call(t, ts, alice, "GET", "/api/pages/"+inside, "")
	var meta extrasItem
	mustJSON(t, body, &meta)
	if code != http.StatusOK || meta.People != 2 {
		t.Fatalf("meta: %d %s", code, body)
	}
}

func testPNG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func put(t *testing.T, url, user, ctype string, body []byte) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("PUT", url, bytes.NewReader(body))
	req.Header.Set(userHeader, user)
	req.Header.Set("Content-Type", ctype)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestThumbnails(t *testing.T) {
	ts := newTestServer(t)
	const alice, bob = "alice@example.com", "bob@example.com"
	call(t, ts, bob, "GET", "/api/me", "")
	code, body := call(t, ts, alice, "POST", "/api/pages", `{"name":"Pic","html":"<p>1</p>"}`)
	id := createdID(t, code, body)

	if code, _ := call(t, ts, alice, "GET", "/api/pages/"+id+"/thumbnail", ""); code != http.StatusNotFound {
		t.Fatalf("no thumbnail yet: %d", code)
	}

	// A large picture is scaled to 640 wide and cut to 400 high.
	code, body = put(t, ts.URL+"/api/pages/"+id+"/versions/1/thumbnail", alice, "image/png", testPNG(t, 1280, 2000, color.RGBA{200, 10, 10, 255}))
	if code != http.StatusOK || !strings.Contains(body, `"thumb"`) {
		t.Fatalf("set: %d %s", code, body)
	}
	var set struct{ Thumb string }
	mustJSON(t, body, &set)

	req, _ := http.NewRequest("GET", ts.URL+"/api/pages/"+id+"/thumbnail?h="+set.Thumb, nil)
	req.Header.Set(userHeader, alice)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(res.Body)
	res.Body.Close()
	if err != nil || res.Header.Get("Content-Type") != "image/jpeg" || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("get: %v %v", err, res.Header)
	}
	if b := img.Bounds(); b.Dx() != 640 || b.Dy() != 400 {
		t.Fatalf("size = %v", b)
	}

	// Listed by hash, and in the page meta with its version.
	code, body = call(t, ts, alice, "GET", "/api/tree", "")
	if !strings.Contains(body, `"thumb":"`+set.Thumb+`"`) {
		t.Fatalf("tree: %s", body)
	}
	code, body = call(t, ts, alice, "GET", "/api/pages/"+id, "")
	if !strings.Contains(body, `"thumbVersion":1`) {
		t.Fatalf("meta: %s", body)
	}

	// A new version shows the old picture until it has its own.
	call(t, ts, alice, "POST", "/api/pages/"+id+"/versions", `{"html":"<p>2</p>"}`)
	if code, _ := call(t, ts, alice, "GET", "/api/pages/"+id+"/thumbnail", ""); code != http.StatusOK {
		t.Fatalf("after v2: %d", code)
	}

	// Not an image; a version that doesn't exist; someone who can't edit.
	if code, _ := put(t, ts.URL+"/api/pages/"+id+"/versions/2/thumbnail", alice, "image/png", []byte("<svg/>")); code != http.StatusBadRequest {
		t.Fatalf("not an image: %d", code)
	}
	if code, _ := put(t, ts.URL+"/api/pages/"+id+"/versions/9/thumbnail", alice, "image/png", testPNG(t, 10, 10, color.White)); code != http.StatusNotFound {
		t.Fatalf("no such version: %d", code)
	}
	if code, _ := put(t, ts.URL+"/api/pages/"+id+"/versions/2/thumbnail", bob, "image/png", testPNG(t, 10, 10, color.White)); code != http.StatusNotFound {
		t.Fatalf("bob, who can't see it: %d", code)
	}
	if code, _ := call(t, ts, bob, "GET", "/api/pages/"+id+"/thumbnail", ""); code != http.StatusNotFound {
		t.Fatalf("bob reads it: %d", code)
	}
	if code, body := call(t, ts, alice, "PUT", "/api/pages/"+id+"/acl", `{"email":"`+bob+`","role":"viewer"}`); code != http.StatusNoContent {
		t.Fatalf("share: %d %s", code, body)
	}
	if code, _ := put(t, ts.URL+"/api/pages/"+id+"/versions/2/thumbnail", bob, "image/png", testPNG(t, 10, 10, color.White)); code != http.StatusForbidden {
		t.Fatalf("a viewer sets it: %d", code)
	}
	if code, _ := call(t, ts, bob, "GET", "/api/pages/"+id+"/thumbnail", ""); code != http.StatusOK {
		t.Fatalf("a viewer reads it: %d", code)
	}
}
