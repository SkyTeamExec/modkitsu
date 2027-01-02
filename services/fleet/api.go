package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

type api struct {
	pool         *pgxpool.Pool
	lookupTXT    func(ctx context.Context, name string) ([]string, error)
	dialable     func(netip.Addr) bool
	hooks        *http.Client // for webhooks
	hookHosts    []string
	verifyRate   int
	publicURL    string
	hub          *hub
	statusParts  map[string]string
	statusEvery  time.Duration
	catalogue    catalogue
	identity     identityv1.IdentityServiceClient // for the role of an owner
	content      contentAPI
	agentDir     string
	offered      func() bool // whether the agent here is signed, so that nodes take it
	metrics      *metrics
	offlineAfter time.Duration
	paypal       *paypal  // nil: plans cannot be paid for here
	mods         sync.Map // server id -> *modsRead
	packs        sync.Map // server id -> *packed
}

type route struct {
	pattern string
	rule    *auth.Rule // nil: anyone may read, and sees their own when signed in
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it. None takes
// an API token.
func (a *api) routes() []route {
	user := &auth.Rule{Role: auth.RoleUser}
	quiet := &auth.Rule{Role: auth.RoleUser, Quiet: true}
	admin := &auth.Rule{Role: auth.RoleAdmin}
	return []route{
		{"GET /v1/listings", nil, a.listListings},
		{"POST /v1/listings", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.createListing},
		{"GET /v1/listings/{id}", nil, a.getListing},
		{"PATCH /v1/listings/{id}", user, a.patchListing},
		{"DELETE /v1/listings/{id}", user, a.deleteListing},
		{"POST /v1/listings/{id}/verify", &auth.Rule{Role: auth.RoleUser, PerIP: a.verifyRate}, a.verifyListing},
		{"POST /v1/nodes/enrollments", &auth.Rule{Role: auth.RoleUser, PerIP: 10}, a.createEnrollment},
		{"POST /v1/agent/enroll", nil, a.enroll},
		{"GET /v1/agent", nil, a.agent},
		{"GET /v1/nodes", user, a.listNodes},
		{"GET /v1/nodes/{id}", user, a.getNode},
		{"PATCH /v1/nodes/{id}", user, a.patchNode},
		{"DELETE /v1/nodes/{id}", user, a.deleteNode},
		{"POST /v1/nodes/{id}/update", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.updateNode},
		{"POST /v1/nodes/{id}/diagnostics", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.diagnoseNode},
		{"GET /v1/nodes/{id}/metrics", user, a.nodeMetrics},
		{"GET /v1/servers/{id}/metrics", user, a.serverMetrics},
		{"GET /v1/loaders", user, a.listLoaders},
		{"GET /v1/loaders/{id}/versions", user, a.listVersions},
		{"GET /v1/loaders/{id}/games", nil, a.loaderGames},
		{"GET /v1/loaders/{id}/build", nil, a.loaderBuild},
		{"GET /v1/servers/{id}/members", user, a.listMembers("server")},
		{"POST /v1/servers/{id}/members", user, a.addMember("server")},
		{"PATCH /v1/servers/{id}/members/{user_id}", user, a.changeMember("server")},
		{"DELETE /v1/servers/{id}/members/{user_id}", user, a.removeMember("server")},
		{"GET /v1/servers/{id}/requests", user, a.listRequests},
		{"POST /v1/servers/{id}/requests/{user_id}", user, a.answerRequest(true)},
		{"DELETE /v1/servers/{id}/requests/{user_id}", user, a.answerRequest(false)},
		{"GET /v1/nodes/{id}/members", user, a.listMembers("node")},
		{"POST /v1/nodes/{id}/members", user, a.addMember("node")},
		{"PATCH /v1/nodes/{id}/members/{user_id}", user, a.changeMember("node")},
		{"DELETE /v1/nodes/{id}/members/{user_id}", user, a.removeMember("node")},
		{"GET /v1/me/server-invitations", user, a.listInvitations},
		{"POST /v1/me/server-invitations/{id}/accept", user, a.acceptInvitation},
		{"DELETE /v1/me/server-invitations/{id}", user, a.declineInvitation},
		{"GET /v1/servers", user, a.listServers},
		{"POST /v1/servers", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.createServer},
		{"GET /v1/servers/{id}", user, a.getServer},
		{"PATCH /v1/servers/{id}", user, a.patchServer},
		{"DELETE /v1/servers/{id}", user, a.deleteServer},
		{"POST /v1/servers/{id}/power", user, a.powerServer},
		{"POST /v1/servers/{id}/reinstall", user, a.reinstallServer},
		{"GET /v1/servers/{id}/files", user, a.listFiles},
		{"POST /v1/servers/{id}/files", user, a.changeFiles},
		{"GET /v1/servers/{id}/files/content", user, a.downloadFile},
		{"PUT /v1/servers/{id}/files/content", user, a.uploadFile},
		{"GET /v1/servers/{id}/content", user, a.listContent},
		{"POST /v1/servers/{id}/content", &auth.Rule{Role: auth.RoleUser, PerIP: 60}, a.installContent},
		{"PATCH /v1/servers/{id}/content", user, a.switchContent},
		{"DELETE /v1/servers/{id}/content", user, a.removeContent},
		{"GET /v1/servers/{id}/client-files", user, a.getClientFiles},
		{"PUT /v1/servers/{id}/client-files", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.putClientFiles},
		{"GET /v1/servers/{id}/content/updates", &auth.Rule{Role: auth.RoleUser, PerIP: 30}, a.updatesOfContent},
		{"GET /v1/agent/transfers/{token}", nil, a.agentFetch},
		{"PUT /v1/agent/transfers/{token}", nil, a.agentSend},
		{"GET /v1/servers/{id}/console", user, a.readConsole},
		{"POST /v1/servers/{id}/console", quiet, a.typeConsole},
		{"POST /v1/servers/{id}/relay-ticket", quiet, a.joinServer},
		{"GET /v1/servers/{id}/page", user, a.getPage},
		{"PUT /v1/servers/{id}/page", user, a.putPage},
		{"POST /v1/servers/{id}/page/code", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.recodePage},
		{"PUT /v1/servers/{id}/pictures/{kind}", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.putPicture},
		{"DELETE /v1/servers/{id}/pictures/{kind}", user, a.deletePicture},
		{"GET /v1/status", nil, a.status},
		{"GET /v1/play", nil, a.listPlayable},
		{"GET /v1/play/{code}", nil, a.getPlayable},
		{"POST /v1/play/{code}/request", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.askToJoin},
		{"GET /v1/play/{code}/mods", nil, a.listMods},
		{"GET /v1/play/{code}/mods/{sha512}/content", user, a.downloadMod},
		{"GET /v1/play/{code}/files", &auth.Rule{Role: auth.RoleUser, PerIP: 60}, a.downloadClientFiles},
		{"GET /v1/play/{code}/pictures/{kind}", nil, a.getPicture},
		{"POST /v1/worlds", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.hostWorld},
		{"POST /v1/worlds/{code}/join", &auth.Rule{Role: auth.RoleUser, PerIP: 30}, a.joinWorld},
		{"POST /v1/relay/enroll", nil, a.enrollRelay},
		{"GET /v1/relay", nil, a.serveRelay},
		{"GET /v1/admin/fleet/relays", admin, a.listRelays},
		{"POST /v1/admin/fleet/relays", admin, a.createRelay},
		{"GET /v1/admin/fleet/relays/{id}", admin, a.getRelay},
		{"GET /v1/admin/fleet/relays/{id}/metrics", admin, a.relayMetrics},
		{"PATCH /v1/admin/fleet/relays/{id}", admin, a.patchRelay},
		{"POST /v1/admin/fleet/relays/{id}/token", admin, a.recodeRelay},
		{"DELETE /v1/admin/fleet/relays/{id}", admin, a.deleteRelay},
		{"GET /agent.sh", nil, a.getInstaller},
		{"GET /agent/{file}", nil, a.getAgent},
		{"GET /v1/servers/{id}/snapshots", user, a.listSnapshots},
		{"POST /v1/servers/{id}/snapshots", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.makeSnapshot},
		{"DELETE /v1/servers/{id}/snapshots/{name}", user, a.deleteSnapshot},
		{"POST /v1/servers/{id}/snapshots/{name}/restore", user, a.restoreSnapshot},
		{"GET /v1/servers/{id}/snapshots/{name}/content", user, a.downloadSnapshot},
		{"GET /v1/me/webhook", user, a.getWebhook},
		{"PUT /v1/me/webhook", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.putWebhook},
		{"DELETE /v1/me/webhook", user, a.deleteWebhook},
		{"GET /v1/me/plan", user, a.myPlan},
		{"GET /v1/plans", nil, a.offeredPlans},
		{"POST /v1/me/subscription", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.subscribe},
		{"DELETE /v1/me/subscription", user, a.unsubscribe},
		{"GET /v1/me/invoices", user, a.myInvoices},
		{"POST /v1/me/invoices/{id}/pay", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.payInvoice},
		{"POST /v1/me/invoices/{id}/capture", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.confirmInvoice},
		{"POST /v1/billing/paypal/webhook", nil, a.paypalWebhook},
		{"GET /v1/admin/fleet/settings", admin, a.getSettings},
		{"PUT /v1/admin/fleet/settings", admin, a.putSettings},
		{"GET /v1/admin/fleet/overview", admin, a.getOverview},
		{"GET /v1/admin/fleet/nodes", admin, a.allNodes},
		{"GET /v1/admin/fleet/servers", admin, a.allServers},
		{"PATCH /v1/admin/fleet/servers/{id}", admin, a.hideServer},
		{"GET /v1/admin/fleet/holders", admin, a.listHolders},
		{"GET /v1/admin/fleet/payments", admin, a.listPayments},
		{"GET /v1/admin/fleet/plans", admin, a.listPlans},
		{"POST /v1/admin/fleet/plans", admin, a.createPlan},
		{"PATCH /v1/admin/fleet/plans/{id}", admin, a.patchPlan},
		{"PUT /v1/admin/fleet/users/{id}/plan", admin, a.givePlan},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		switch {
		case slices.Contains([]string{"POST /v1/agent/enroll", "GET /v1/agent", "POST /v1/relay/enroll", "GET /v1/relay"}, r.pattern):
			// An agent or relay has no session; the token or its key is the credential.
			mux.Handle(r.pattern, m.Public(30, h))
			continue
		case r.pattern == "POST /v1/billing/paypal/webhook":
			mux.Handle(r.pattern, m.Public(300, h)) // PayPal signs what it sends, from few addresses
			continue
		case r.pattern == "GET /v1/loaders/{id}/build" || r.pattern == "GET /v1/loaders/{id}/games":
			mux.Handle(r.pattern, m.Public(60, h)) // it asks other sites, and needs nobody to be known
			continue
		case r.rule == nil:
			mux.Handle(r.pattern, m.Optional("", h)) // no token has the empty scope
			continue
		}
		mux.Handle(r.pattern, m.Protect(*r.rule, h))
	}
}

func caller(r *http.Request) auth.Principal {
	p, _ := auth.From(r.Context())
	return p
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return id, httpx.ErrNotFound
	}
	return id, nil
}

// open hides the platform from everyone but admins until it is switched on.
func (a *api) open(r *http.Request) error {
	if caller(r).Role.AtLeast(auth.RoleAdmin) {
		return nil
	}
	var on bool
	if err := a.pool.QueryRow(r.Context(), "SELECT open FROM settings").Scan(&on); err != nil {
		return err
	}
	if !on {
		return httpx.ErrNotFound
	}
	return nil
}

type platformSettings struct {
	Open bool `json:"open"`
}

func (a *api) getSettings(w http.ResponseWriter, r *http.Request) error {
	var s platformSettings
	if err := a.pool.QueryRow(r.Context(), "SELECT open FROM settings").Scan(&s.Open); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

func (a *api) putSettings(w http.ResponseWriter, r *http.Request) error {
	s, ok := httpx.DecodeJSON[platformSettings](w, r)
	if !ok {
		return nil
	}
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), "UPDATE settings SET open = $1", s.Open); err != nil {
			return err
		}
		return audit(r.Context(), tx, caller(r).UserID, "settings.update", uuid.Nil, s)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

// audit records a change in the transaction that makes it. data must not hold
// anything personal or secret.
func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action string, target uuid.UUID, data any) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var on, by *uuid.UUID // NULL when the action has no one thing as its target, or nobody did it
	if target != uuid.Nil {
		on = &target
	}
	if actor != uuid.Nil {
		by = &actor
	}
	_, err = tx.Exec(ctx, "INSERT INTO audit_log (id, actor_id, action, target_id, data) VALUES ($1, $2, $3, $4, $5)",
		id, by, action, on, b)
	return err
}

// paging reads ?limit= (1 to 100) and ?cursor=, an id before which to continue.
func paging(r *http.Request) (limit int, before uuid.UUID, err error) {
	limit, before = 20, uuid.Max
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > 100 {
			return 0, before, httpx.Invalid("invalid_limit", "limit must be 1 to 100")
		}
	}
	if v := q.Get("cursor"); v != "" {
		if before, err = uuid.Parse(v); err != nil {
			return 0, before, httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
	}
	return limit, before, nil
}
