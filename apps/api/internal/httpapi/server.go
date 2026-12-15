// Package httpapi holds the HTTP routes. The server keeps no state of its
// own, so any number of copies can run behind the proxy.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reports"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

type Server struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
	Log   *slog.Logger

	Line  *auth.LineVerifier
	Phone *phone.Crypto
	OTP   phone.Provider
	Queue *queue.Queue

	OTPFixedCode string
	Turnstile    *Turnstile // bot check; nil or no secret = off
	WebURL       string     // the customers' app on the web: https://app.sluxpop.com
	AdminToken   string     // optional: lets scripts call /v1/admin/* with a bearer token
	AdminSealer  *adminauth.Sealer
	AdminIssuer  string           // name shown in the authenticator app
	Images       *images.Store    // image uploads; nil = off (admins paste image links)
	Embed        *search.Embedder // search by meaning; nil = off
	Interpreter  *search.Chain    // language models, in order, read long search texts; nil = off
	Reports      *reports.Sender  // email reports

	campaigns rowCache
	home      homeCache
	texts     textsCache
	search    searchCache
	llmFlight flight // one language-model call per search text at a time
	stats     appStats
	dash      dashCache
	rules     rulesCache // login_settings

	paused   atomic.Bool  // no new claims; kept by WatchPause
	pauseSeq atomic.Int64 // changes made here
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /v1/ping", s.ping)

	mux.HandleFunc("GET /v1/auth/config", s.authConfig)
	mux.HandleFunc("POST /v1/auth/line", s.authLine)
	mux.HandleFunc("POST /v1/auth/otp", s.loginOTP)
	mux.HandleFunc("POST /v1/auth/verify", s.act("customer.login", "", "", s.loginVerify))
	mux.HandleFunc("POST /v1/auth/logout", s.requireUser(s.act("customer.logout", "", "", s.logout)))
	mux.HandleFunc("GET /v1/me", s.requireUser(s.me))
	mux.HandleFunc("PUT /v1/me/profile", s.requireUser(s.act("customer.profile_save", "", "", s.saveProfile)))
	mux.HandleFunc("POST /v1/me/picture", s.requireUser(s.act("customer.picture_save", "", "", s.savePicture)))
	mux.HandleFunc("DELETE /v1/me/picture", s.requireUser(s.act("customer.picture_remove", "", "", s.removePicture)))
	mux.HandleFunc("PUT /v1/me/province", s.requireUser(s.act("customer.province_set", "", "", s.setProvince)))
	mux.HandleFunc("GET /v1/seo/head", s.seoHeadHTML)
	mux.HandleFunc("GET /v1/provinces", s.listProvinces)
	mux.HandleFunc("GET /v1/texts/{lang}", s.appTexts)
	mux.HandleFunc("POST /v1/human", s.optionalUser(s.human))

	mux.HandleFunc("GET /v1/campaigns/{id}", s.optionalUser(s.getCampaign))
	mux.HandleFunc("POST /v1/campaigns/{id}/claim", s.requireUser(s.act("coupon.claim", "campaign", "id", s.claim)))
	mux.HandleFunc("GET /v1/campaigns/{id}/status", s.requireUser(s.claimStatus))
	mux.HandleFunc("POST /v1/app/open", s.requireUser(s.appOpen))
	mux.HandleFunc("GET /v1/home", s.requireUser(s.homeFeed))
	mux.HandleFunc("GET /v1/home/list", s.requireUser(s.homeList))
	mux.HandleFunc("GET /v1/places", s.requireUser(s.nearPlaces))
	mux.HandleFunc("POST /v1/home/events", s.requireUser(s.homeEvents))
	mux.HandleFunc("GET /v1/search", s.requireUser(s.searchCampaigns))
	mux.HandleFunc("GET /v1/search/suggest", s.requireUser(s.searchSuggest))
	mux.HandleFunc("POST /v1/search/click", s.requireUser(s.searchClick))
	mux.HandleFunc("GET /v1/me/claims", s.requireUser(s.myClaims))
	mux.HandleFunc("GET /v1/me/claims/{campaignId}/details", s.requireUser(s.claimDetails))
	mux.HandleFunc("POST /v1/me/claims/{campaignId}/redeem", s.requireUser(s.act("coupon.redeem", "campaign", "campaignId", s.redeemClaim)))
	mux.HandleFunc("POST /v1/me/claims/{campaignId}/used", s.requireUser(s.act("coupon.self_use", "campaign", "campaignId", s.selfUseClaim)))

	mux.HandleFunc("GET /v1/shop/options", s.requireUser(s.shopOptions))
	mux.HandleFunc("GET /v1/shop/link-name", s.requireUser(s.shopLinkName))
	mux.HandleFunc("POST /v1/shop/photo", s.requireUser(s.shopPhoto))
	mux.HandleFunc("GET /v1/shop/applications", s.requireUser(s.myApplications))
	mux.HandleFunc("POST /v1/shop/applications", s.requireUser(s.act("shop.application_send", "", "", s.sendApplication)))
	mux.HandleFunc("PUT /v1/shop/applications/{id}", s.requireUser(s.act("shop.application_send", "application", "id", s.sendApplication)))

	mux.HandleFunc("POST /v1/admin/auth/login", s.adminLogin)
	mux.HandleFunc("POST /v1/admin/auth/mfa", s.adminMFA)
	mux.HandleFunc("POST /v1/admin/auth/setup/check", s.adminSetupCheck)
	mux.HandleFunc("POST /v1/admin/auth/setup/start", s.adminSetupStart)
	mux.HandleFunc("POST /v1/admin/auth/setup/finish", s.adminSetupFinish)
	mux.HandleFunc("GET /v1/admin/auth/me", s.requireAdmin(s.adminMe))
	mux.HandleFunc("POST /v1/admin/auth/recovery", s.requireAdmin(s.adminNewRecovery))
	mux.HandleFunc("GET /v1/admin/customers", s.requireCare(s.adminCustomers))
	mux.HandleFunc("GET /v1/admin/customers/{id}", s.requireCare(s.adminCustomer))
	mux.HandleFunc("GET /v1/admin/customers/{id}/phone", s.requireCare(s.adminCustomerPhone))
	mux.HandleFunc("POST /v1/admin/customers/{id}/otp-unlock", s.requireCare(s.adminCustomerOTPUnlock))
	mux.HandleFunc("POST /v1/admin/customers/{id}/logout", s.requireCare(s.adminCustomerLogout))
	mux.HandleFunc("POST /v1/admin/customers/{id}/phone-reset", s.requireCare(s.adminCustomerPhoneReset))
	mux.HandleFunc("POST /v1/admin/customers/{id}/block", s.requireCare(s.adminCustomerBlock))
	mux.HandleFunc("POST /v1/admin/customers/{id}/birth-date", s.requireCare(s.adminCustomerBirthDate))
	mux.HandleFunc("POST /v1/admin/customers/{id}/delete", s.requireCare(s.adminCustomerDelete))
	mux.HandleFunc("POST /v1/admin/customers/{id}/claims/{claim}/restore", s.requireCare(s.adminCustomerRestore))
	mux.HandleFunc("GET /v1/admin/reports", s.requireCare(s.adminReports))
	mux.HandleFunc("GET /v1/admin/reports/options", s.requireCare(s.adminReportOptions))
	mux.HandleFunc("POST /v1/admin/reports/preview", s.requireCare(s.adminReportPreview))
	mux.HandleFunc("POST /v1/admin/reports", s.requireCare(s.adminReportCreate))
	mux.HandleFunc("PUT /v1/admin/reports/{id}", s.requireCare(s.adminReportUpdate))
	mux.HandleFunc("DELETE /v1/admin/reports/{id}", s.requireCare(s.adminReportDelete))
	mux.HandleFunc("GET /v1/admin/reports/{id}/sends", s.requireCare(s.adminReportSends))
	mux.HandleFunc("POST /v1/admin/reports/{id}/test", s.requireCare(s.adminReportTest))
	mux.HandleFunc("GET /v1/admin/login", s.requireOwner(s.adminLoginSettings))
	mux.HandleFunc("PUT /v1/admin/login", s.requireOwner(s.adminSaveLogin))
	mux.HandleFunc("GET /v1/admin/users", s.requireOwner(s.adminUsers))
	mux.HandleFunc("POST /v1/admin/users", s.requireOwner(s.adminInviteUser))
	mux.HandleFunc("PATCH /v1/admin/users/{id}", s.requireOwner(s.adminUpdateUser))
	mux.HandleFunc("POST /v1/admin/users/{id}/reset", s.requireOwner(s.adminResetUser))
	mux.HandleFunc("POST /v1/admin/auth/logout", s.requireAdmin(s.adminLogout))
	mux.HandleFunc("GET /v1/admin/workspaces", s.requireAdmin(s.adminWorkspaces))
	mux.HandleFunc("POST /v1/admin/workspaces", s.requireAdmin(s.adminCreateWorkspace))
	mux.HandleFunc("GET /v1/admin/campaigns", s.requireAdmin(s.adminListCampaigns))
	mux.HandleFunc("POST /v1/admin/campaigns", s.requireAdmin(s.adminCreateCampaign))
	mux.HandleFunc("POST /v1/admin/coupons/import", s.requireAdmin(s.adminImportCoupons))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}/campaigns/{id}", s.requireAdmin(s.adminUpdateCampaign))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/campaigns/{id}/claims", s.requireAdmin(s.adminClaims))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/campaigns/{id}/codes", s.requireAdmin(s.adminCampaignCodes))
	mux.HandleFunc("POST /v1/admin/images", s.requireAdmin(s.adminUploadImage))
	mux.HandleFunc("GET /v1/admin/home", s.requireAdmin(s.adminHome))
	mux.HandleFunc("POST /v1/admin/home/banners", s.requireAdmin(s.adminSaveBanner))
	mux.HandleFunc("PATCH /v1/admin/home/banners/{id}", s.requireAdmin(s.adminSaveBanner))
	mux.HandleFunc("POST /v1/admin/home/shelves", s.requireAdmin(s.adminSaveShelf))
	mux.HandleFunc("PATCH /v1/admin/home/shelves/{id}", s.requireAdmin(s.adminSaveShelf))
	mux.HandleFunc("DELETE /v1/admin/home/{kind}/{id}", s.requireAdmin(s.adminDeleteHomeItem))
	mux.HandleFunc("PUT /v1/admin/home/{kind}/order", s.requireAdmin(s.adminOrderHome))
	mux.HandleFunc("GET /v1/admin/home/stats/{id}", s.requireAdmin(s.adminHomeStats))
	mux.HandleFunc("GET /v1/admin/near", s.requireAdmin(s.adminNear))
	mux.HandleFunc("PUT /v1/admin/near", s.requireAdmin(s.adminSaveNear))
	mux.HandleFunc("GET /v1/admin/series", s.requireAdmin(s.adminSeries))
	mux.HandleFunc("GET /v1/admin/boosts", s.requireAdmin(s.adminBoosts))
	mux.HandleFunc("PUT /v1/admin/boosts", s.requireAdmin(s.adminSetBoost))
	mux.HandleFunc("POST /v1/admin/series", s.requireAdmin(s.adminSaveSeries))
	mux.HandleFunc("PUT /v1/admin/series", s.requireAdmin(s.adminSaveSeries))
	mux.HandleFunc("DELETE /v1/admin/series", s.requireAdmin(s.adminDeleteSeries))
	mux.HandleFunc("GET /v1/admin/texts", s.requireAdmin(s.adminTexts))
	mux.HandleFunc("PUT /v1/admin/texts", s.requireAdmin(s.adminSaveText))
	mux.HandleFunc("GET /v1/admin/texts/export", s.requireAdmin(s.adminExportTexts))
	mux.HandleFunc("POST /v1/admin/texts/import", s.requireAdmin(s.adminImportTexts))
	mux.HandleFunc("GET /v1/admin/system", s.requireAdmin(s.adminSystem))
	mux.HandleFunc("GET /v1/admin/system/claims", s.requireAdmin(s.adminPause))
	mux.HandleFunc("PUT /v1/admin/system/claims", s.requireOwner(s.adminSetPause))
	mux.HandleFunc("GET /v1/admin/link-domains", s.requireAdmin(s.adminLinkDomains))
	mux.HandleFunc("PUT /v1/admin/link-domains", s.requireOwner(s.adminSetLinkDomains))
	mux.HandleFunc("GET /v1/admin/search", s.requireAdmin(s.adminSearch))
	mux.HandleFunc("GET /v1/admin/search/wanted", s.requireAdmin(s.adminWanted))
	mux.HandleFunc("POST /v1/admin/search/synonyms", s.requireAdmin(s.adminSaveSynonyms))
	mux.HandleFunc("PATCH /v1/admin/search/synonyms/{id}", s.requireAdmin(s.adminSaveSynonyms))
	mux.HandleFunc("DELETE /v1/admin/search/synonyms/{id}", s.requireAdmin(s.adminDeleteSynonyms))
	mux.HandleFunc("POST /v1/admin/search/brands", s.requireAdmin(s.adminSaveBrand))
	mux.HandleFunc("PATCH /v1/admin/search/brands/{id}", s.requireAdmin(s.adminSaveBrand))
	mux.HandleFunc("DELETE /v1/admin/search/brands/{id}", s.requireAdmin(s.adminDeleteBrand))
	mux.HandleFunc("PATCH /v1/admin/search/interpretations", s.requireAdmin(s.adminMarkInterpretation))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}", s.requireAdmin(s.adminUpdateWorkspace))
	mux.HandleFunc("PUT /v1/admin/workspaces/{ws}/link-name", s.requireAdmin(s.adminSetShopLink))
	mux.HandleFunc("GET /v1/admin/shops/applications", s.requireCare(s.adminApplications))
	mux.HandleFunc("GET /v1/admin/shops/applications/waiting", s.requireAdmin(s.adminApplicationsWaiting))
	mux.HandleFunc("GET /v1/admin/shops/applications/{id}/checks", s.requireCare(s.adminApplicationChecks))
	mux.HandleFunc("POST /v1/admin/shops/applications/{id}/reply", s.requireCare(s.adminReplyApplication))
	mux.HandleFunc("POST /v1/admin/shops/applications/{id}/approve", s.requireCare(s.adminApproveApplication))
	mux.HandleFunc("GET /v1/admin/link-names", s.requireAdmin(s.adminLinkNames))
	mux.HandleFunc("POST /v1/admin/link-names", s.requireAdmin(s.adminAddLinkName))
	mux.HandleFunc("GET /v1/admin/link-names/check", s.requireAdmin(s.adminCheckLinkName))
	mux.HandleFunc("DELETE /v1/admin/link-names/{name}", s.requireAdmin(s.adminDeleteLinkName))
	mux.HandleFunc("GET /v1/admin/seo", s.requireAdmin(s.adminSEO))
	mux.HandleFunc("PUT /v1/admin/seo", s.requireAdmin(s.adminSaveSEO))
	mux.HandleFunc("GET /v1/admin/areas", s.requireAdmin(s.adminAreas))
	mux.HandleFunc("POST /v1/admin/areas", s.requireAdmin(s.adminSaveArea))
	mux.HandleFunc("PATCH /v1/admin/areas/{id}", s.requireAdmin(s.adminSaveArea))
	mux.HandleFunc("DELETE /v1/admin/areas/{id}", s.requireAdmin(s.adminDeleteArea))
	mux.HandleFunc("GET /v1/admin/provinces", s.requireAdmin(s.adminProvinces))
	mux.HandleFunc("GET /v1/admin/branches", s.requireAdmin(s.adminBranches))
	mux.HandleFunc("POST /v1/admin/places", s.requireAdmin(s.adminSavePlace))
	mux.HandleFunc("PATCH /v1/admin/places/{id}", s.requireAdmin(s.adminSavePlace))
	mux.HandleFunc("DELETE /v1/admin/places/{id}", s.requireAdmin(s.adminDeletePlace))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/branches", s.requireAdmin(s.adminSaveBranch))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}/branches/{id}", s.requireAdmin(s.adminSaveBranch))
	mux.HandleFunc("DELETE /v1/admin/workspaces/{ws}/branches/{id}", s.requireAdmin(s.adminDeleteBranch))
	mux.HandleFunc("GET /v1/admin/coupons", s.requireAdmin(s.adminAllCoupons))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/coupons", s.requireAdmin(s.adminShopCoupons))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/campaigns/{id}/word", s.requireAdmin(s.adminTryWord))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/campaigns/{id}/words", s.requireAdmin(s.adminChangeWord))
	mux.HandleFunc("GET /v1/admin/screens", s.requireAdmin(s.adminScreens))
	mux.HandleFunc("POST /v1/admin/screens", s.requireAdmin(s.adminCreateScreen))
	mux.HandleFunc("DELETE /v1/admin/screens/{id}", s.requireAdmin(s.adminRevokeScreen))
	// The executive dashboard: a signed-in admin, or a TV with a screen link.
	mux.HandleFunc("POST /v1/admin/dashboard/open", s.openScreen)
	mux.HandleFunc("GET /v1/admin/dashboard/now", s.requireScreen(s.dashNow))
	mux.HandleFunc("GET /v1/admin/dashboard/app", s.requireScreen(s.dashApp))
	mux.HandleFunc("GET /v1/admin/dashboard/redeemed", s.requireScreen(s.dashRedeemed))
	mux.HandleFunc("GET /v1/admin/dashboard/campaigns/{id}", s.requireScreen(s.dashCampaign))
	mux.HandleFunc("GET /v1/admin/dashboard/word", s.requireScreen(s.dashWord))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/claims/{claim}/redeem", s.requireAdmin(s.adminSetRedeemed))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/claims/{claim}/events", s.requireAdmin(s.adminRedeemEvents))
	return s.logRequests(mux)
}

// healthz: the process is alive (used by Docker to restart a hung container).
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz: dependencies are reachable (used by a load balancer to route traffic).
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	checks := map[string]string{"db": "ok", "redis": "ok"}
	status := http.StatusOK
	if err := s.DB.Ping(ctx); err != nil {
		checks["db"] = "down"
		status = http.StatusServiceUnavailable
	}
	if err := s.Redis.Ping(ctx).Err(); err != nil {
		checks["redis"] = "down"
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, checks)
}

func (s *Server) ping(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "pong"})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// Every request gets its own reference code, made here: one sent by
		// the caller is not trusted.
		id := reqid.New()
		w.Header().Set("X-Request-Id", id)
		r = r.WithContext(reqid.With(r.Context(), id))
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" {
			return
		}
		level := slog.LevelInfo
		if rec.status >= 500 {
			level = slog.LevelError
		}
		s.Log.Log(r.Context(), level, "http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
