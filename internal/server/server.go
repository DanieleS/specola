// Package server wires the HTTP surface: OIDC auth routes, the JSON API, the
// sandboxed page viewer, and the embedded SPA.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danieles/specola/internal/auth"
	"github.com/danieles/specola/internal/backend"
	"github.com/danieles/specola/internal/config"
	"github.com/danieles/specola/internal/mcpserver"
	"github.com/danieles/specola/internal/store"
	"github.com/danieles/specola/internal/webui"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

type ctxKey int

const identityKey ctxKey = iota

type Server struct {
	cfg  *config.Config
	st   *store.Store
	auth *auth.Auth // nil in trusted-header and dev-bypass modes
	mux  http.Handler

	// seen holds the subs already recorded in app_user by this process, for the
	// modes that have no login step to hook (trusted header, dev bypass).
	seen sync.Map

	// With a separate view origin: requests for viewHost go to viewMux, which
	// serves only rendered pages, authorized by view tokens.
	viewHost string
	viewMux  http.Handler
	tokens   *viewTokens

	// runner runs page backends; nil when they are disabled.
	runner *backend.Runner
	// calls counts the backend calls running per user and page.
	calls callLimiter
	// streams counts the event streams open per user and page, and per
	// public link.
	streams callLimiter
	// usedMarks holds when this process last recorded, per page id, that
	// the runner holds data for it (backenddata.go).
	usedMarks sync.Map
	// now and purgeEvery drive the purge of dormant backend data; tests
	// change them.
	now        func() time.Time
	purgeEvery time.Duration
	// push holds this replica's push streams (push.go); publicLimits the
	// public links' call budgets (publicshell.go).
	push         pushHub
	publicLimits rateLimiter
	// visitorLimits bounds how fast public links get new visitors
	// (visitors.go).
	visitorLimits rateLimiter
	// cron runs the pages' scheduled jobs (cron.go).
	cron cronState
}

// New builds the server. a is nil unless Specola runs its own OIDC login.
// tokens verifies MCP access tokens and is required when cfg.MCPMode() is
// "oauth"; it is ignored otherwise.
func New(cfg *config.Config, st *store.Store, a *auth.Auth, tokens mcpauth.TokenVerifier) *Server {
	s := &Server{cfg: cfg, st: st, auth: a, now: time.Now, purgeEvery: purgeEvery}
	s.visitorLimits.perIP, s.visitorLimits.perLink = newVisitorsPerIP, newVisitorsPerLink
	// Test hooks (config.go: dev bypass only), for e2e/backends.mjs.
	s.cron.every = cfg.TestCronEvery
	if off := cfg.TestClockOffset; off != 0 {
		s.now = func() time.Time { return time.Now().Add(off) }
	}
	if cfg.BackendsEnabled() {
		s.runner = backend.NewRunner(cfg.RunnerURL, cfg.RunnerToken)
	}
	if a != nil {
		a.OnLogin = func(ctx context.Context, id auth.Identity, name string) error {
			return st.UpsertUser(ctx, id.Sub, id.Email, name)
		}
	}

	r := chi.NewRouter()
	// Compress: pages are text, often with their data inlined, and shrink
	// several times over; so does the SPA bundle. Only the types chi lists as
	// compressible are touched (HTML, CSS, JS, JSON, SVG).
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer, middleware.Compress(5))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	if a != nil {
		r.Get("/auth/login", a.Login)
		r.Get("/auth/callback", a.Callback)
		r.Get("/auth/logout", a.Logout)
	}

	s.mountMCP(r, tokens)

	// The runner's side of the internal API: on the app origin only, and
	// for the runner only (its token); anything else under /internal/ is
	// 404 rather than the SPA shell.
	r.Get("/internal/runner/code/{versionId}", s.handleRunnerCode)
	s.routesPush(r)
	r.Handle("/internal/*", http.NotFoundHandler())

	// The token is the credential: no session needed, so agents can curl it.
	r.Put("/upload/{token}", s.handleUpload)
	// The Vite plugin, as an npm package anyone can install.
	// Any other path under /tools/ answers 404 rather than the SPA shell.
	r.Get("/tools/*", s.handleTool)
	r.Head("/tools/*", s.handleTool)
	r.Route("/upload/bundle/{token}", func(r chi.Router) {
		r.Get("/", s.handleBundleUploadInfo)
		r.Post("/manifest", s.handleBundleManifest)
		r.Put("/blobs/{sha256}", s.handleBundleBlob)
		r.Post("/commit", s.handleBundleCommit)
	})

	// Public links: the token is the credential, and no session is involved.
	// Pages are served for any path below their own too, so an app using the
	// History API can reload and deep link (docs/spa-bundles.md, "Routing").
	if cfg.ViewOrigin == "" {
		s.routesPublic(r)
		// Bundle files: the key is the capability. HEAD too, so a client
		// checking a file isn't answered by the SPA shell.
		r.Get("/b/{key}/*", s.handleBundleFile)
		r.Head("/b/{key}/*", s.handleBundleFile)
	}

	if cfg.ViewOrigin != "" {
		s.viewHost = cfg.ViewHost()
		s.tokens = newViewTokens(cfg.SessionSecret)
		vr := chi.NewRouter()
		vr.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer, middleware.Compress(5))
		vr.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
		// The token in the path, so that pushState keeps it; the older
		// /view/{id}?t= form still works.
		vr.Get("/t/{token}/view/{id}", s.handleTokenView)
		vr.Get("/t/{token}/view/{id}/*", s.handleTokenView)
		vr.Get("/view/{id}", s.handleTokenView)
		vr.Get("/view/{id}/*", s.handleTokenView)
		s.routesPublic(vr)
		s.routesAppIcons(vr)
		vr.Get("/b/{key}/*", s.handleBundleFile)
		vr.Head("/b/{key}/*", s.handleBundleFile)
		s.viewMux = vr
	}

	// Page apps' icons need no session (apps.go); any other path under
	// /app/ than an app's own answers 404 rather than the SPA shell.
	s.routesAppIcons(r)
	r.Handle("/app/*", http.NotFoundHandler())

	r.Group(func(r chi.Router) {
		// What follows acts for whoever the browser is signed in as (a
		// cookie, a proxy's header, the dev user): a request that changes
		// something must come from Specola's own pages, not from another
		// site's form or script. Clients that are not browsers send neither
		// Sec-Fetch-Site nor Origin and pass.
		r.Use(http.NewCrossOriginProtection().Handler)
		r.Use(s.requireAuth)
		s.routesApps(r)
		if cfg.ViewOrigin == "" {
			r.Get("/view/{id}", s.handleView)
			r.Get("/view/{id}/*", s.handleView)
		}
		r.Route("/api", func(r chi.Router) {
			r.Get("/me", s.handleMe)
			r.Get("/me/preferences", s.handlePreferences)
			r.Put("/me/preferences", s.handleSetPreferences)
			r.Get("/folders/{id}/conventions", s.handleFolderConventions)
			r.Put("/folders/{id}/conventions", s.handleSetFolderConventions)
			r.Delete("/folders/{id}/conventions", s.handleDeleteFolderConventions)
			r.Get("/tree", s.handleTree)
			r.Get("/folders/{id}", s.handleFolderTrail)
			r.Post("/folders", s.handleCreateFolder)
			r.Post("/pages", s.handleCreatePage)
			r.Get("/pages/{id}", s.handlePageMeta)
			r.Get("/pages/{id}/app", s.handleAppSettings)
			r.Put("/pages/{id}/app", s.handleSetAppSettings)
			r.Delete("/pages/{id}/app", s.handleResetApp)
			r.Put("/pages/{id}/app/icon", s.handleSetAppIcon)
			r.Delete("/pages/{id}/app/icon", s.handleDeleteAppIcon)
			r.Get("/pages/{id}/versions", s.handleVersions)
			r.Post("/pages/{id}/versions", s.handleAddVersion)
			r.Get("/pages/{id}/versions/{v}/files", s.handleVersionFiles)
			r.Put("/pages/{id}/versions/{v}/thumbnail", s.handleSetThumbnail)
			r.Get("/pages/{id}/thumbnail", s.handleThumbnail)
			r.Post("/bundle-uploads", s.handleCreateBundleUpload)
			// A page's backend: any method, any path below x/.
			r.HandleFunc("/pages/{id}/x", s.handleBackendCall)
			r.HandleFunc("/pages/{id}/x/*", s.handleBackendCall)
			r.Get("/pages/{id}/backend/logs", s.handleBackendLogs)
			r.Get("/pages/{id}/backend/data", s.handleBackendDataInfo)
			r.Post("/pages/{id}/backend/snapshots", s.handleCreateSnapshot)
			r.Delete("/pages/{id}/backend/snapshots/{sid}", s.handleDeleteSnapshot)
			r.Post("/pages/{id}/backend/snapshots/{sid}/restore", s.handleRestoreSnapshot)
			r.Get("/pages/{id}/backend/export", s.handleBackendExport)
			r.Put("/pages/{id}/backend/import", s.handleBackendImport)
			r.Post("/pages/{id}/backend/wipe", s.handleBackendWipe)
			r.Get("/pages/{id}/backend/my-data", s.handleMyData)
			r.Delete("/pages/{id}/backend/my-data", s.handleDeleteMyData)
			r.Get("/pages/{id}/data", s.handlePageData)
			r.Patch("/pages/{id}/data", s.handleUpdatePageData)
			r.Delete("/pages/{id}/data", s.handleClearPageData)
			r.Get("/pages/{id}/links", s.handleListLinks)
			r.Post("/pages/{id}/links", s.handleCreateLink)
			r.Delete("/pages/{id}/links/{link}", s.handleRevokeLink)
			s.routesSecrets(r)
			s.routesCron(r)
			r.Get("/shared", s.handleShared)
			r.Get("/archived", s.handleArchived)
			r.Get("/favorites", s.handleFavorites)
			r.Get("/search", s.handleSearch)
			for _, k := range []string{"pages", "folders"} {
				r.Patch("/"+k+"/{id}", s.handleUpdateItem)
				r.Post("/"+k+"/{id}/archive", s.handleArchive)
				r.Post("/"+k+"/{id}/unarchive", s.handleUnarchive)
				r.Put("/"+k+"/{id}/favorite", s.handleFavorite)
				r.Delete("/"+k+"/{id}/favorite", s.handleFavorite)
				r.Get("/"+k+"/{id}/acl", s.handleListShares)
				r.Get("/"+k+"/{id}/acl/inherited", s.handleInheritedShares)
				r.Put("/"+k+"/{id}/acl", s.handleShare)
				r.Delete("/"+k+"/{id}/acl", s.handleUnshare)
			}
		})
	})

	// With a separate view origin, the app origin never serves page HTML.
	if cfg.ViewOrigin != "" {
		r.Get("/view/*", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "pages are served from "+cfg.ViewOrigin, http.StatusNotFound)
		})
		r.Get("/s/*", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "public links are served from "+cfg.ViewOrigin, http.StatusNotFound)
		})
		r.HandleFunc("/p/*", http.NotFound)
		bundleElsewhere := func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "bundle files are served from "+cfg.ViewOrigin, http.StatusNotFound)
		}
		r.Get("/b/*", bundleElsewhere)
		r.Head("/b/*", bundleElsewhere)
	}

	// Everything else is the SPA (public shell; data endpoints above are gated).
	r.Handle("/*", webui.Handler())

	s.mux = r
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A byte range is of the stored representation: compressing the part
	// would make it meaningless, so ranges are answered uncompressed.
	// A backend call is streamed through chunk by chunk, and a compressor
	// would hold chunks back; the handler may compress its own answer. So
	// are the backend data downloads.
	if r.Header.Get("Range") != "" || isBackendCall(r.URL.Path) || isBackendDownload(r.URL.Path) {
		r.Header.Del("Accept-Encoding")
	}
	r = withPeer(r)
	if s.viewMux != nil && strings.EqualFold(r.Host, s.viewHost) {
		s.viewMux.ServeHTTP(w, r)
		return
	}
	s.mux.ServeHTTP(w, r)
}

// requireAuth resolves the caller's identity (OIDC session, trusted proxy
// header, or the dev bypass) and stashes it in the request context.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id auth.Identity
		switch {
		case s.cfg.TrustedUserHeader != "":
			// The header value is the subject. Proxies commonly send an email
			// there, so use it as the email too when it looks like one.
			id.Sub = strings.TrimSpace(r.Header.Get(s.cfg.TrustedUserHeader))
			if strings.Contains(id.Sub, "@") {
				id.Email = id.Sub
			}
			s.recordUser(r.Context(), id)
		case s.auth != nil:
			id = s.auth.Identity(r)
		default:
			id = auth.Identity{Sub: s.cfg.DevAuthEmail, Email: s.cfg.DevAuthEmail}
			s.recordUser(r.Context(), id)
		}
		if id.Sub == "" {
			// Only our own OIDC flow can recover an anonymous browser request.
			// It comes back where it was going (a page app, say).
			if s.auth != nil && !strings.HasPrefix(r.URL.Path, "/api") {
				http.Redirect(w, r, "/auth/login?next="+url.QueryEscape(auth.SafeNext(r.URL.RequestURI())), http.StatusFound)
				return
			}
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, id)))
	})
}

// mountMCP serves the MCP endpoint at /mcp according to cfg.MCPMode().
func (s *Server) mountMCP(r chi.Router, tokens mcpauth.TokenVerifier) {
	opts := mcpserver.Options{
		BaseURL:       s.cfg.AppBaseURL,
		PublicLinkURL: s.publicLinkURL,
		PluginURL:     s.pluginURL(),
		BundleBase:    s.bundleBase,
		OnUser:        s.recordUser,
		Backends: func() mcpserver.BackendState {
			b := s.backendUploadState()
			return mcpserver.BackendState{Enabled: b.Enabled, Available: b.Available, Reason: b.Reason}
		},
	}
	s.mcpBackendOptions(&opts)
	switch s.cfg.MCPMode() {
	case "oauth":
		// RFC 9728 metadata, at the root and at the path-suffixed location
		// clients derive from the resource URL.
		metaURL := s.cfg.AppBaseURL + "/.well-known/oauth-protected-resource"
		meta := mcpauth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
			Resource:             s.cfg.MCPResource,
			AuthorizationServers: []string{s.cfg.OIDCIssuer},
			// Without this, MCP clients fall back to every scope the issuer
			// publishes, and Logto answers invalid_scope to a client that
			// identifies itself with a metadata document (CIMD): it grants
			// those only openid and offline_access.
			ScopesSupported:        []string{"openid", "offline_access"},
			BearerMethodsSupported: []string{"header"},
			ResourceName:           "Specola",
		})
		r.Handle("/.well-known/oauth-protected-resource", meta)
		r.Handle("/.well-known/oauth-protected-resource/mcp", meta)
		bearer := mcpauth.RequireBearerToken(tokens, &mcpauth.RequireBearerTokenOptions{
			ResourceMetadataURL: metaURL,
			ClockSkew:           time.Minute,
		})
		r.Handle("/mcp", bearer(mcpserver.Handler(s.st, opts)))
	case "dev":
		// No tokens locally: every request acts as the dev user.
		opts.LocalhostProtection = true
		dev := &mcpauth.TokenInfo{UserID: s.cfg.DevAuthEmail, Extra: map[string]any{"email": s.cfg.DevAuthEmail}}
		verify := mcpauth.RequireBearerToken(func(context.Context, string, *http.Request) (*mcpauth.TokenInfo, error) {
			ti := *dev
			ti.Expiration = time.Now().Add(time.Hour)
			return &ti, nil
		}, nil)
		h := verify(mcpserver.Handler(s.st, opts))
		r.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("Authorization", "Bearer dev")
			h.ServeHTTP(w, r)
		}))
	}
}

// recordUser upserts app_user the first time this process sees a sub. A failure
// is logged and retried on the next request rather than failing this one.
func (s *Server) recordUser(ctx context.Context, id auth.Identity) {
	if id.Sub == "" {
		return
	}
	if _, done := s.seen.Load(id.Sub); done {
		return
	}
	if err := s.st.UpsertUser(ctx, id.Sub, id.Email, ""); err != nil {
		slog.Warn("record user", "err", err)
		return
	}
	s.seen.Store(id.Sub, struct{}{})
}

func identityOf(ctx context.Context) auth.Identity {
	v, _ := ctx.Value(identityKey).(auth.Identity)
	return v
}

func subOf(ctx context.Context) string { return identityOf(ctx).Sub }

// meResp is the signed-in user, and what the app needs to know about the
// instance.
type meResp struct {
	auth.Identity
	Backends backendState `json:"backends"`
	MCP      mcpState     `json:"mcp"`
}

// mcpState tells the UI whether agents can connect, and where: the guide to
// connecting coding agents shows it.
type mcpState struct {
	// Mode is "oauth", "dev", or "" when the endpoint is off.
	Mode string `json:"mode"`
	URL  string `json:"url,omitempty"`
}

func (s *Server) mcpState() mcpState {
	m := mcpState{Mode: s.cfg.MCPMode()}
	if m.Mode != "" {
		m.URL = s.cfg.AppBaseURL + "/mcp"
	}
	return m
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, meResp{Identity: identityOf(r.Context()), Backends: s.backendState(), MCP: s.mcpState()})
}

func (s *Server) handleTree(w http.ResponseWriter, r *http.Request) {
	var parent *string
	if p := strings.TrimSpace(r.URL.Query().Get("parent")); p != "" {
		parent = &p
	}
	items, err := s.st.Tree(r.Context(), subOf(r.Context()), parent)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// handleFolderTrail tells where a folder is, so a link to it can show the
// way there.
func (s *Server) handleFolderTrail(w http.ResponseWriter, r *http.Request) {
	t, err := s.st.FolderTrail(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type createFolderReq struct {
	Name     string  `json:"name"`
	ParentID *string `json:"parentId"`
}

func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var req createFolderReq
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	id, err := s.st.CreateFolder(r.Context(), req.ParentID, req.Name, subOf(r.Context()))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

type createPageReq struct {
	Name     string  `json:"name"`
	HTML     string  `json:"html"`
	FolderID *string `json:"folderId"`
	Note     string  `json:"note"`
}

func (s *Server) handleCreatePage(w http.ResponseWriter, r *http.Request) {
	var req createPageReq
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" || req.HTML == "" {
		http.Error(w, "name and html are required", http.StatusBadRequest)
		return
	}
	id, version, err := s.st.CreatePage(r.Context(), req.FolderID, req.Name, req.HTML, req.Note, subOf(r.Context()))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "version": version})
}

// addVersionReq carries either new HTML or the number of an earlier version to
// restore as the new one, and optionally a note on what changed.
type addVersionReq struct {
	HTML        string `json:"html"`
	RestoreFrom int    `json:"restoreFrom"`
	Note        string `json:"note"`
}

func (s *Server) handleAddVersion(w http.ResponseWriter, r *http.Request) {
	var req addVersionReq
	if !decode(w, r, &req) {
		return
	}
	if (req.HTML == "") == (req.RestoreFrom == 0) {
		http.Error(w, "send either html or restoreFrom", http.StatusBadRequest)
		return
	}
	var (
		version int
		err     error
	)
	if req.RestoreFrom != 0 {
		version, err = s.st.RestoreVersion(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"), req.RestoreFrom, req.Note)
		if err == nil {
			// A restored backend version runs at once: its dependencies may
			// have been removed long ago. Started, not waited for.
			id := chi.URLParam(r, "id")
			go s.prepareBackend(context.WithoutCancel(r.Context()), id, 0)
		}
	} else {
		version, err = s.st.AddVersion(r.Context(), chi.URLParam(r, "id"), req.HTML, req.Note, subOf(r.Context()))
	}
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"version": version})
}

// pageMetaResp adds where to load the rendered page from: /view/{id} on the
// app origin, or a token URL on the separate view origin; whether the page
// has backend data, and when it will be purged if that is within a week.
type pageMetaResp struct {
	*store.PageMeta
	ViewURL string `json:"viewUrl"`
	// AppURL is where the page is installed as an app (apps.go).
	AppURL         string     `json:"appUrl"`
	BackendData    bool       `json:"backendData"`
	BackendPurgeAt *time.Time `json:"backendPurgeAt,omitempty"`
	// BackendSecretsMissing: for owners and editors of a backend page
	// (secrets.go).
	BackendSecretsMissing []string `json:"backendSecretsMissing,omitzero"`
}

func (s *Server) handlePageMeta(w http.ResponseWriter, r *http.Request) {
	meta, err := s.st.PageMeta(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	missing, err := s.backendSecretsMissing(r, meta)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pageMetaResp{
		PageMeta: meta, ViewURL: s.viewURL(subOf(r.Context()), meta.ID), AppURL: "/app/" + meta.ID + "/",
		BackendData: meta.BackendData, BackendPurgeAt: s.backendPurgeAt(meta.BackendDormantSince),
		BackendSecretsMissing: missing,
	})
}

func (s *Server) viewURL(sub, id string) string {
	if s.tokens == nil {
		return "/view/" + id
	}
	return s.cfg.ViewOrigin + "/t/" + s.tokens.mint(sub, id, time.Now()) + "/view/" + id
}

func (s *Server) handlePageData(w http.ResponseWriter, r *http.Request) {
	data, err := s.st.PageData(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, data)
}

// pageDataReq changes a user's page data at once: clear drops everything
// first, then the keys in remove are dropped and those in set written.
type pageDataReq struct {
	Clear  bool              `json:"clear"`
	Set    map[string]string `json:"set"`
	Remove []string          `json:"remove"`
}

func (s *Server) handleUpdatePageData(w http.ResponseWriter, r *http.Request) {
	var req pageDataReq
	if !decode(w, r, &req) {
		return
	}
	err := s.st.UpdatePageData(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"),
		store.PageDataChange{Clear: req.Clear, Set: req.Set, Remove: req.Remove})
	if err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleClearPageData(w http.ResponseWriter, r *http.Request) {
	if err := s.st.UpdatePageData(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"), store.PageDataChange{Clear: true}); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	vs, err := s.st.Versions(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, vs)
}

// updateItemReq renames and/or moves an item. ParentID is raw so that an
// explicit null (move to the root) differs from leaving it out (don't move).
type updateItemReq struct {
	Name     *string         `json:"name"`
	ParentID json.RawMessage `json:"parentId"`
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	var req updateItemReq
	if !decode(w, r, &req) {
		return
	}
	ctx, sub, kind, id := r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id")
	if req.ParentID != nil {
		var dest *string
		if err := json.Unmarshal(req.ParentID, &dest); err != nil {
			http.Error(w, "parentId must be a folder id or null", http.StatusBadRequest)
			return
		}
		if err := s.st.Move(ctx, sub, kind, id, dest); err != nil {
			httpError(w, err)
			return
		}
	}
	if req.Name != nil {
		if err := s.st.Rename(ctx, sub, kind, id, *req.Name); err != nil {
			httpError(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleArchive(w http.ResponseWriter, r *http.Request) {
	if err := s.st.Archive(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id")); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnarchive(w http.ResponseWriter, r *http.Request) {
	if err := s.st.Unarchive(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id")); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// archivedItem is an archived item, with when its backend data will be
// purged if that is within a week; for a folder, the first purge among the
// pages inside it.
type archivedItem struct {
	store.TreeItem
	BackendPurgeAt *time.Time `json:"backendPurgeAt,omitempty"`
}

func (s *Server) handleArchived(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.Archived(r.Context(), subOf(r.Context()))
	if err != nil {
		httpError(w, err)
		return
	}
	out := make([]archivedItem, len(items))
	var pages, folders []string
	for i, it := range items {
		out[i].TreeItem = it
		if it.Kind == "page" {
			pages = append(pages, it.ID)
		} else {
			folders = append(folders, it.ID)
		}
	}
	// Only worth asking when something is ever purged here.
	if s.runner != nil && s.cfg.BackendPurgeAfterDays > 0 {
		dormant, err := s.st.BackendDormancy(r.Context(), pages)
		if err != nil {
			httpError(w, err)
			return
		}
		// Pages inside an archived folder are purged too, but they are not
		// listed and can't be opened: their folder carries the first date.
		inFolders, err := s.st.BackendFolderDormancy(r.Context(), folders)
		if err != nil {
			httpError(w, err)
			return
		}
		for i, it := range out {
			since, ok := dormant[it.ID]
			if it.Kind != "page" {
				since, ok = inFolders[it.ID]
			}
			if ok {
				out[i].BackendPurgeAt = s.backendPurgeAt(&since)
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleFavorites(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.Favorites(r.Context(), subOf(r.Context()))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// handleFavorite stars an item on PUT and unstars it on DELETE.
func (s *Server) handleFavorite(w http.ResponseWriter, r *http.Request) {
	on := r.Method == http.MethodPut
	if err := s.st.SetFavorite(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id"), on); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleShared(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.SharedWithMe(r.Context(), subOf(r.Context()))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	res, err := s.st.Search(r.Context(), subOf(r.Context()), r.URL.Query().Get("q"), 50)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// itemKind maps the /api/{pages|folders}/... path segment to a store kind.
func itemKind(r *http.Request) store.ItemKind {
	if strings.HasPrefix(r.URL.Path, "/api/folders/") {
		return store.KindFolder
	}
	return store.KindPage
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	shares, err := s.st.Shares(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shares)
}

type shareReq struct {
	// Email names the subject; Sub may be given instead.
	Email string `json:"email"`
	Sub   string `json:"sub"`
	Role  string `json:"role"`
}

func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	var req shareReq
	if !decode(w, r, &req) {
		return
	}
	role, ok := store.ParseShareRole(req.Role)
	if !ok {
		http.Error(w, `role must be "viewer" or "editor"`, http.StatusBadRequest)
		return
	}
	subject := strings.TrimSpace(req.Sub)
	if subject == "" {
		if strings.TrimSpace(req.Email) == "" {
			http.Error(w, "email is required", http.StatusBadRequest)
			return
		}
		var err error
		if subject, err = s.st.UserByEmail(r.Context(), req.Email); err != nil {
			httpError(w, err)
			return
		}
	}
	if err := s.st.Share(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id"), subject, role); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnshare(w http.ResponseWriter, r *http.Request) {
	subject := strings.TrimSpace(r.URL.Query().Get("sub"))
	if subject == "" {
		http.Error(w, "sub query parameter is required", http.StatusBadRequest)
		return
	}
	if err := s.st.Unshare(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id"), subject); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleView serves a page on the app origin, as the signed-in user.
func (s *Server) handleView(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	s.serveView(w, r, subOf(r.Context()), id, "/view/"+id)
}

// handleTokenView serves a page on the separate view origin, as the user named
// by the view token: in the path (/t/{token}/view/{id}), or in ?t= for the
// older /view/{id} form.
func (s *Server) handleTokenView(w http.ResponseWriter, r *http.Request) {
	id, token := chi.URLParam(r, "id"), chi.URLParam(r, "token")
	basename := "/t/" + token + "/view/" + id
	if token == "" {
		token, basename = r.URL.Query().Get("t"), "/view/"+id
	}
	sub, err := s.tokens.verify(token, id, time.Now())
	if err != nil {
		http.Error(w, "this link has expired; open the page from Specola again", http.StatusForbidden)
		return
	}
	s.serveView(w, r, sub, id, basename)
}

// serveView serves a page's stored HTML, with the page SDK added: the current
// version, or ?v=N. basename is the path prefix it is served under, for any
// path below it. The CSP sandbox puts the page on an opaque origin so its
// scripts cannot read Specola's cookies or call its API; frame-ancestors keeps
// other sites from framing it, and no-referrer keeps a view token out of the
// page's requests.
//
// Caching is private, since access is per user. A numbered version never
// changes, so the browser keeps it for good; the viewer always asks for one.
// The current version is revalidated on every load against its content hash,
// which answers 304 without reading the HTML out of the database. Caches are
// per URL, and what is sent depends on the URL only through basename.
func (s *Server) serveView(w http.ResponseWriter, r *http.Request, sub, id, basename string) {
	ctx := r.Context()
	ancestors := "'self'"
	if s.tokens != nil {
		ancestors = s.cfg.AppBaseURL
		// The app keeps pages for offline viewing by fetching them; the token
		// in the URL is the credential, so no cookies are involved. (It reads
		// a closed version's 410 too.)
		w.Header().Set("Access-Control-Allow-Origin", s.cfg.AppBaseURL)
	}
	var (
		n   int
		err error
	)
	numbered := r.URL.Query().Get("v") != ""
	if numbered {
		if n, err = strconv.Atoi(r.URL.Query().Get("v")); err != nil || n < 1 {
			http.Error(w, "v must be a version number", http.StatusBadRequest)
			return
		}
	} else {
		var hash string
		if n, hash, err = s.st.CurrentVersion(ctx, sub, id); err != nil {
			httpError(w, err)
			return
		}
		// Weak: the same version is sent gzipped or not, depending on the client.
		// The SDK's version, the basename and whether backends are enabled are
		// in it too, since they are part of what is sent (the bundle's base is
		// in hash).
		etag := `W/"` + hash + "." + sdkVersion + "." + shortHash(basename) + "." + s.bootBackendTag() + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, no-cache")
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	sv, err := s.st.ServeVersion(ctx, sub, id, n)
	if errors.Is(err, store.ErrSuperseded) {
		writeSuperseded(w, ancestors, s.cfg.AppBaseURL+"/page/"+id)
		return
	}
	if err != nil {
		w.Header().Del("Cache-Control")
		w.Header().Del("ETag")
		httpError(w, err)
		return
	}
	if numbered {
		// A numbered version never changes, but on a page with a backend
		// whether it can be opened does: it closes when another version
		// becomes current. With backends on, any page can get one later
		// (and close every older version then), so none is cached for good.
		if sv.Backend || sv.PageBackend || s.runner != nil {
			w.Header().Set("Cache-Control", "private, no-cache")
		} else {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
	}
	writePage(w, s.pageHTML(sv.HTML, sv.BundleKey), ancestors, s.boot(sv, basename))
}

// shortHash is a few hex digits of s's sha256, enough to tell values apart
// in an ETag.
func shortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:4])
}

// etagMatches reports whether an If-None-Match header names etag. Comparison
// is weak, as RFC 9110 requires for If-None-Match.
func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || strings.TrimPrefix(t, "W/") == want {
			return true
		}
	}
	return false
}

// maxUploadBytes bounds a page uploaded through a grant. Grants exist for pages
// too large to inline in a tool argument, so this is well above the JSON limit.
const maxUploadBytes = 64 << 20

// handleUpload redeems an upload grant with the raw HTML request body.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	// The token first: anyone can send this request, and the body is read
	// into memory.
	if err := s.st.CheckUploadGrant(r.Context(), chi.URLParam(r, "token")); err != nil {
		httpError(w, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadBytes))
	if err != nil {
		http.Error(w, "body too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	if len(body) == 0 {
		http.Error(w, "empty body: send the HTML as the request body", http.StatusBadRequest)
		return
	}
	id, version, err := s.st.RedeemUpload(r.Context(), chi.URLParam(r, "token"), string(body))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": id, "version": version, "url": s.cfg.AppBaseURL + "/page/" + id,
	})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(dst); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case errors.Is(err, store.ErrGrantGone), errors.Is(err, store.ErrLinkExpired):
		http.Error(w, err.Error(), http.StatusGone)
		return
	case errors.Is(err, store.ErrForbidden):
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	case errors.Is(err, store.ErrBackendPinned):
		backendError(w, http.StatusBadRequest, "backend-pinned", err.Error())
		return
	case errors.Is(err, store.ErrBackendDisabled):
		backendError(w, http.StatusBadRequest, "backend-disabled", err.Error())
		return
	case errors.Is(err, store.ErrGrantKind), errors.Is(err, store.ErrUnknownUser), errors.Is(err, store.ErrSelfShare):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var missing *store.ErrMissingBlobs
	if errors.As(err, &missing) {
		writeJSON(w, http.StatusConflict, map[string][]string{"missing": missing.Missing})
		return
	}
	var invalid *store.ErrInvalid
	if errors.As(err, &invalid) {
		http.Error(w, invalid.Reason, http.StatusBadRequest)
		return
	}
	slog.Error("request failed", "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}
