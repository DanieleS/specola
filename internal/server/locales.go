package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
)

// Translations of the web app ship inside it (web/src/locales). An instance
// can add languages, or change some of the built-in messages, without
// rebuilding: SPECOLA_LOCALES_DIR holds <lang>.json files, served here and
// merged by the app over its own (web/src/lib/i18n.svelte.ts).
//
//	GET /locales/index.json  the languages the directory has: ["de","pt-BR"]
//	GET /locales/{lang}.json one of them, as it is on disk
//
// Without the directory both answer as if it were empty. They need no
// session: the sign-in page is translated too.

// localeFile is a BCP 47-ish language tag and .json: "it.json", "pt-BR.json".
var localeFile = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8}){0,2}\.json$`)

// maxLocaleBytes bounds one file: the built-in English is a few tens of KB.
const maxLocaleBytes = 1 << 20

func (s *Server) handleLocale(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if name == "index.json" {
		writeJSON(w, http.StatusOK, s.localeIndex())
		return
	}
	if s.cfg.LocalesDir == "" || !localeFile.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(filepath.Join(s.cfg.LocalesDir, name))
	if err != nil || len(b) > maxLocaleBytes {
		http.NotFound(w, r)
		return
	}
	// Only a JSON object of strings is a translation; anything else would
	// break the app, so it is refused here, where the admin can see why.
	var msgs map[string]string
	if err := json.Unmarshal(b, &msgs); err != nil {
		http.Error(w, "SPECOLA_LOCALES_DIR/"+name+" is not a JSON object of strings: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, msgs)
}

func (s *Server) localeIndex() []string {
	out := []string{}
	if s.cfg.LocalesDir == "" {
		return out
	}
	entries, err := os.ReadDir(s.cfg.LocalesDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() && localeFile.MatchString(e.Name()) {
			out = append(out, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(out)
	return out
}
