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
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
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
	OTPPerHour   int // most OTP codes sent in an hour, all customers together; 0 = no limit
	OTPPerDay    int // the same for a day and a month, Thai time (otpbudget.go)
	OTPPerMonth  int
	Turnstile    *Turnstile // bot check; nil or no secret = off
	WebURL       string     // the customers' app on the web: https://app.sluxpop.com
	LiffID       string     // of the app in LINE, for shops' links; "" = they open the web app
	VendorURL    string     // the shops' back office: https://vendor.sluxpop.com
	AdminToken   string     // optional: lets scripts call /v1/admin/* with a bearer token
	AdminSealer  *adminauth.Sealer
	AdminIssuer  string           // name shown in the authenticator app
	Images       *images.Store    // image uploads; nil = off (admins paste image links)
	Embed        *search.Embedder // search by meaning; nil = off
	Interpreter  *search.Chain    // language models, in order, read long search texts; nil = off
	Reports      *reports.Sender  // email reports

	campaigns rowCache
	home      homeCache
	badgesNow badgeCache
	site      siteHomeCache
	pages     shopPages
	cards     shareCards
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
	mux.HandleFunc("POST /v1/auth/pass", notActing(s.requireUser(s.sessionPass)))
	mux.HandleFunc("POST /v1/auth/pass/use", s.act("customer.login_pass", "", "", s.useSessionPass))
	mux.HandleFunc("POST /v1/auth/logout", s.requireUser(s.act("customer.logout", "", "", s.logout)))
	mux.HandleFunc("GET /v1/me", s.requireUser(s.me))
	mux.HandleFunc("PUT /v1/me/profile", s.requireUser(s.act("customer.profile_save", "", "", s.saveProfile)))
	mux.HandleFunc("POST /v1/me/picture", s.requireUser(s.act("customer.picture_save", "", "", s.upload(s.savePicture))))
	mux.HandleFunc("DELETE /v1/me/picture", s.requireUser(s.act("customer.picture_remove", "", "", s.removePicture)))
	mux.HandleFunc("PUT /v1/me/province", s.requireUser(s.act("customer.province_set", "", "", s.setProvince)))
	mux.HandleFunc("GET /v1/seo/head", s.seoHeadHTML)
	mux.HandleFunc("GET /v1/share/{id}", s.sharePicture)
	mux.HandleFunc("GET /v1/provinces", s.listProvinces)
	mux.HandleFunc("GET /v1/texts/{lang}", s.appTexts)
	mux.HandleFunc("POST /v1/human", s.optionalUser(s.human))

	mux.HandleFunc("GET /v1/shop-page", s.optionalUser(s.customerShopPage))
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
	mux.HandleFunc("POST /v1/me/claims/{campaignId}/start", s.requireUser(s.act("coupon.use_start", "campaign", "campaignId", s.startUse)))
	mux.HandleFunc("POST /v1/me/claims/{campaignId}/scan-code", s.requireUser(s.myScanCode))
	mux.HandleFunc("GET /v1/me/claims/{campaignId}/scan-code", s.requireUser(s.myScanState))
	mux.HandleFunc("POST /v1/me/claims/{campaignId}/used", s.requireUser(s.act("coupon.self_use", "campaign", "campaignId", s.selfUseClaim)))

	// The shop back office (its own website, same customer sign-in).
	mux.HandleFunc("GET /v1/vendor/me", s.vendorMeRoute())
	mux.HandleFunc("POST /v1/vendor/act/end", s.vendorActEnd)
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/help", s.shopCan(perm.ShopOverview, s.vendorShopHelp))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/usage", s.shopCan(perm.ShopOverview, s.vendorUsage))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/overview", s.shopCan(perm.ShopOverview, s.vendorOverview))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/account", s.shopCan(perm.ShopBilling, s.vendorAccount))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/page", s.shopCan(perm.ShopPage, s.vendorShopPage))
	mux.HandleFunc("PUT /v1/vendor/shops/{ws}/page", s.shopCan(perm.ShopPage, s.vendorSaveShopPage))
	mux.HandleFunc("PUT /v1/vendor/shops/{ws}/visibility", s.shopCan(perm.ShopPage, s.vendorSetVisibility))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/logo", s.shopCan(perm.ShopPage, s.vendorLogo))
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/images", s.shopCan(perm.ShopPage, s.upload(s.vendorPicture)))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/branches", s.shopCan(perm.ShopBranches, s.vendorBranches))
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/branches", s.shopCan(perm.ShopBranchEdit, s.vendorOpenBranch))
	mux.HandleFunc("PATCH /v1/vendor/shops/{ws}/branches/{id}", s.shopCan(perm.ShopBranchEdit, s.vendorChangeBranch))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/branches/options", s.shopCan(perm.ShopBranchEdit, s.vendorBranchOptions))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/coupons", s.shopCan(perm.ShopCoupons, s.vendorCoupons))
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/coupons", s.shopCan(perm.ShopCouponsEdit, s.vendorSaveCoupon))
	mux.HandleFunc("PUT /v1/vendor/shops/{ws}/coupons/{id}", s.shopCan(perm.ShopCouponsEdit, s.vendorSaveCoupon))
	mux.HandleFunc("PATCH /v1/vendor/shops/{ws}/coupons/{id}", s.shopCan(perm.ShopCouponsEdit, s.vendorChangeCoupon))
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/coupons/images", s.shopCan(perm.ShopCouponsEdit, s.upload(s.vendorCouponPicture)))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/team", s.shopCan(perm.ShopTeam, s.vendorTeam))
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/invites", s.shopCan(perm.ShopTeam, s.vendorCreateInvite))
	mux.HandleFunc("DELETE /v1/vendor/shops/{ws}/invites/{id}", s.shopCan(perm.ShopTeam, s.vendorRevokeInvite))
	mux.HandleFunc("PATCH /v1/vendor/shops/{ws}/members/{user}", s.shopCan(perm.ShopTeam, s.vendorUpdateMember))
	mux.HandleFunc("DELETE /v1/vendor/shops/{ws}/members/{user}", notActing(s.requireUser(s.vendorRemoveMember))) // leaving needs no permission
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/scan", s.shopCan(perm.ShopRedeem, s.vendorScan))
	mux.HandleFunc("GET /v1/vendor/shops/{ws}/recent", s.shopCan(perm.ShopRedeem, s.vendorRecent))
	mux.HandleFunc("POST /v1/vendor/shops/{ws}/uses/{claim}/undo", s.shopCan(perm.ShopRedeem, s.vendorUndoUse))
	mux.HandleFunc("POST /v1/vendor/invites/check", s.vendorInviteCheck)
	mux.HandleFunc("POST /v1/vendor/invites/preview", s.requireUser(s.vendorInvitePreview))
	mux.HandleFunc("POST /v1/vendor/invites/accept", s.requireUser(s.vendorInviteAccept))
	mux.HandleFunc("GET /v1/shop/options", s.requireUser(s.shopOptions))
	mux.HandleFunc("POST /v1/shop/photo", s.requireUser(s.upload(s.shopPhoto)))
	mux.HandleFunc("GET /v1/shop/invite", s.requireUser(s.shopInvite))
	mux.HandleFunc("POST /v1/shop/invite", s.requireUser(s.act("shop.invite_open", "site_application", "", s.claimShopInvite)))
	mux.HandleFunc("GET /v1/shop/applications", s.requireUser(s.myApplications))
	mux.HandleFunc("POST /v1/shop/applications", s.requireUser(s.act("shop.application_send", "", "", s.sendApplication)))
	mux.HandleFunc("PUT /v1/shop/applications/{id}", s.requireUser(s.act("shop.application_send", "application", "id", s.sendApplication)))

	// The website's first page: the coupons open now, no sign-in.
	mux.HandleFunc("GET /v1/site/home", s.siteHome)

	// The website's form (sluxpop.com/apply): no sign-in.
	mux.HandleFunc("GET /v1/apply/options", s.applyOptions)
	mux.HandleFunc("POST /v1/apply", s.act("site.apply", "site_application", "", s.siteApply))

	mux.HandleFunc("POST /v1/admin/auth/login", s.adminLogin)
	mux.HandleFunc("POST /v1/admin/auth/mfa", s.adminMFA)
	mux.HandleFunc("POST /v1/admin/auth/setup/check", s.adminSetupCheck)
	mux.HandleFunc("POST /v1/admin/auth/setup/start", s.adminSetupStart)
	mux.HandleFunc("POST /v1/admin/auth/setup/finish", s.adminSetupFinish)
	mux.HandleFunc("GET /v1/admin/auth/me", s.requireAdmin(s.adminMe))
	mux.HandleFunc("POST /v1/admin/auth/recovery", s.requireAdmin(s.adminNewRecovery))
	mux.HandleFunc("GET /v1/admin/customers", s.can(perm.CustomersView, s.adminCustomers))
	mux.HandleFunc("GET /v1/admin/customers/{id}", s.can(perm.CustomersView, s.adminCustomer))
	mux.HandleFunc("GET /v1/admin/customers/{id}/phone", s.can(perm.CustomersPhone, s.adminCustomerPhone))
	mux.HandleFunc("POST /v1/admin/customers/{id}/otp-unlock", s.can(perm.CustomersManage, s.adminCustomerOTPUnlock))
	mux.HandleFunc("POST /v1/admin/customers/{id}/logout", s.can(perm.CustomersManage, s.adminCustomerLogout))
	mux.HandleFunc("POST /v1/admin/customers/{id}/phone-reset", s.can(perm.CustomersManage, s.adminCustomerPhoneReset))
	mux.HandleFunc("POST /v1/admin/customers/{id}/block", s.can(perm.CustomersManage, s.adminCustomerBlock))
	mux.HandleFunc("POST /v1/admin/customers/{id}/birth-date", s.can(perm.CustomersManage, s.adminCustomerBirthDate))
	mux.HandleFunc("POST /v1/admin/customers/{id}/delete", s.can(perm.CustomersDelete, s.adminCustomerDelete))
	mux.HandleFunc("POST /v1/admin/customers/{id}/claims/{claim}/restore", s.can(perm.CustomersManage, s.adminCustomerRestore))
	mux.HandleFunc("GET /v1/admin/reports", s.can(perm.ReportsManage, s.adminReports))
	mux.HandleFunc("GET /v1/admin/reports/options", s.can(perm.ReportsManage, s.adminReportOptions))
	mux.HandleFunc("POST /v1/admin/reports/preview", s.can(perm.ReportsManage, s.adminReportPreview))
	mux.HandleFunc("POST /v1/admin/reports", s.can(perm.ReportsManage, s.adminReportCreate))
	mux.HandleFunc("PUT /v1/admin/reports/{id}", s.can(perm.ReportsManage, s.adminReportUpdate))
	mux.HandleFunc("DELETE /v1/admin/reports/{id}", s.can(perm.ReportsManage, s.adminReportDelete))
	mux.HandleFunc("GET /v1/admin/reports/{id}/sends", s.can(perm.ReportsManage, s.adminReportSends))
	mux.HandleFunc("POST /v1/admin/reports/{id}/test", s.can(perm.ReportsManage, s.adminReportTest))
	mux.HandleFunc("GET /v1/admin/login", s.can(perm.AdminsManage, s.adminLoginSettings))
	mux.HandleFunc("PUT /v1/admin/login", s.can(perm.AdminsManage, s.adminSaveLogin))
	mux.HandleFunc("GET /v1/admin/users", s.can(perm.AdminsManage, s.adminUsers))
	mux.HandleFunc("GET /v1/admin/roles", s.can(perm.AdminsManage, s.adminRoles))
	mux.HandleFunc("POST /v1/admin/roles", s.can(perm.AdminsManage, s.adminCreateRole))
	mux.HandleFunc("PATCH /v1/admin/roles/{id}", s.can(perm.AdminsManage, s.adminUpdateRole))
	mux.HandleFunc("POST /v1/admin/roles/{id}/delete", s.can(perm.AdminsManage, s.adminDeleteRole))
	mux.HandleFunc("POST /v1/admin/users", s.can(perm.AdminsManage, s.adminInviteUser))
	mux.HandleFunc("PATCH /v1/admin/users/{id}", s.can(perm.AdminsManage, s.adminUpdateUser))
	mux.HandleFunc("POST /v1/admin/users/{id}/reset", s.can(perm.AdminsManage, s.adminResetUser))
	mux.HandleFunc("POST /v1/admin/auth/logout", s.requireAdmin(s.adminLogout))
	mux.HandleFunc("GET /v1/admin/workspaces", s.requireAdmin(s.adminWorkspaces))
	mux.HandleFunc("POST /v1/admin/workspaces", s.can(perm.ShopsEdit, s.adminCreateWorkspace))
	mux.HandleFunc("GET /v1/admin/campaigns", s.can(perm.CampaignsView, s.adminListCampaigns))
	mux.HandleFunc("POST /v1/admin/campaigns", s.can(perm.CampaignsEdit, s.adminCreateCampaign))
	mux.HandleFunc("POST /v1/admin/coupons/import", s.can(perm.CampaignsEdit, s.adminImportCoupons))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}/campaigns/{id}", s.can(perm.CampaignsEdit, s.adminUpdateCampaign))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/campaigns/{id}/claims", s.can(perm.ClaimsView, s.adminClaims))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/campaigns/{id}/codes", s.can(perm.ClaimsView, s.adminCampaignCodes))
	mux.HandleFunc("POST /v1/admin/images", s.canAny(pictureForms, s.upload(s.adminUploadImage)))
	mux.HandleFunc("GET /v1/admin/home", s.can(perm.HomeEdit, s.adminHome))
	mux.HandleFunc("POST /v1/admin/home/banners", s.can(perm.HomeEdit, s.adminSaveBanner))
	mux.HandleFunc("PATCH /v1/admin/home/banners/{id}", s.can(perm.HomeEdit, s.adminSaveBanner))
	mux.HandleFunc("POST /v1/admin/home/shelves", s.can(perm.HomeEdit, s.adminSaveShelf))
	mux.HandleFunc("PATCH /v1/admin/home/shelves/{id}", s.can(perm.HomeEdit, s.adminSaveShelf))
	mux.HandleFunc("DELETE /v1/admin/home/{kind}/{id}", s.can(perm.HomeEdit, s.adminDeleteHomeItem))
	mux.HandleFunc("PUT /v1/admin/home/{kind}/order", s.can(perm.HomeEdit, s.adminOrderHome))
	mux.HandleFunc("GET /v1/admin/home/stats/{id}", s.can(perm.HomeEdit, s.adminHomeStats))
	mux.HandleFunc("GET /v1/admin/near", s.can(perm.HomeEdit, s.adminNear))
	mux.HandleFunc("PUT /v1/admin/near", s.can(perm.HomeEdit, s.adminSaveNear))
	mux.HandleFunc("GET /v1/admin/series", s.can(perm.CampaignsView, s.adminSeries))
	mux.HandleFunc("GET /v1/admin/boosts", s.can(perm.HomeEdit, s.adminBoosts))
	mux.HandleFunc("PUT /v1/admin/boosts", s.can(perm.HomeEdit, s.adminSetBoost))
	mux.HandleFunc("POST /v1/admin/series", s.can(perm.CampaignsEdit, s.adminSaveSeries))
	mux.HandleFunc("PUT /v1/admin/series", s.can(perm.CampaignsEdit, s.adminSaveSeries))
	mux.HandleFunc("DELETE /v1/admin/series", s.can(perm.CampaignsEdit, s.adminDeleteSeries))
	mux.HandleFunc("GET /v1/admin/texts", s.can(perm.ContentEdit, s.adminTexts))
	mux.HandleFunc("PUT /v1/admin/texts", s.can(perm.ContentEdit, s.adminSaveText))
	mux.HandleFunc("GET /v1/admin/texts/export", s.can(perm.ContentEdit, s.adminExportTexts))
	mux.HandleFunc("POST /v1/admin/texts/import", s.can(perm.ContentEdit, s.adminImportTexts))
	mux.HandleFunc("GET /v1/admin/system", s.can(perm.SystemView, s.adminSystem))
	mux.HandleFunc("GET /v1/admin/system/claims", s.requireAdmin(s.adminPause)) // the "paused" banner, for everyone
	mux.HandleFunc("PUT /v1/admin/system/claims", s.can(perm.SystemPause, s.adminSetPause))
	mux.HandleFunc("GET /v1/admin/system/otp-budget", s.can(perm.SystemView, s.adminOTPBudget))
	mux.HandleFunc("PUT /v1/admin/system/otp-budget", s.can(perm.SystemOTPBudget, s.adminSetOTPBudget))
	mux.HandleFunc("GET /v1/admin/link-domains", s.requireAdmin(s.adminLinkDomains))
	mux.HandleFunc("PUT /v1/admin/link-domains", s.can(perm.LinksDomains, s.adminSetLinkDomains))
	mux.HandleFunc("GET /v1/admin/search", s.can(perm.SearchEdit, s.adminSearch))
	mux.HandleFunc("GET /v1/admin/search/wanted", s.can(perm.SearchEdit, s.adminWanted))
	mux.HandleFunc("POST /v1/admin/search/synonyms", s.can(perm.SearchEdit, s.adminSaveSynonyms))
	mux.HandleFunc("PATCH /v1/admin/search/synonyms/{id}", s.can(perm.SearchEdit, s.adminSaveSynonyms))
	mux.HandleFunc("DELETE /v1/admin/search/synonyms/{id}", s.can(perm.SearchEdit, s.adminDeleteSynonyms))
	mux.HandleFunc("POST /v1/admin/search/brands", s.can(perm.SearchEdit, s.adminSaveBrand))
	mux.HandleFunc("PATCH /v1/admin/search/brands/{id}", s.can(perm.SearchEdit, s.adminSaveBrand))
	mux.HandleFunc("DELETE /v1/admin/search/brands/{id}", s.can(perm.SearchEdit, s.adminDeleteBrand))
	mux.HandleFunc("PATCH /v1/admin/search/interpretations", s.can(perm.SearchEdit, s.adminMarkInterpretation))
	mux.HandleFunc("GET /v1/admin/shops/trials", s.can(perm.ShopsView, s.adminTrials))
	mux.HandleFunc("GET /v1/admin/shops/badges", s.can(perm.ShopsView, s.adminBadges))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}", s.can(perm.ShopsEdit, s.adminUpdateWorkspace))
	mux.HandleFunc("PUT /v1/admin/workspaces/{ws}/link-name", s.can(perm.ShopsEdit, s.adminSetShopLink))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/page", s.can(perm.ShopsView, s.adminShopPage))
	mux.HandleFunc("PUT /v1/admin/workspaces/{ws}/page", s.can(perm.ShopsEdit, s.adminSaveShopPage))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/logo", s.can(perm.ShopsView, s.adminLogo))
	mux.HandleFunc("PUT /v1/admin/workspaces/{ws}/visibility", s.can(perm.ShopsEdit, s.adminSetVisibility))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/links", s.can(perm.ShopsEdit, s.adminAddShopLink))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/links/{code}/close", s.can(perm.ShopsEdit, s.adminCloseShopLink))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/team", s.can(perm.ShopsView, s.adminShopTeam))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/team/invites", s.can(perm.ShopsAccounts, s.adminShopInvite))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/team/invites/{id}/revoke", s.can(perm.ShopsAccounts, s.adminShopRevokeInvite))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}/team/{user}", s.can(perm.ShopsAccounts, s.adminShopUpdateMember))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/team/{user}/remove", s.can(perm.ShopsAccounts, s.adminShopRemoveMember))
	mux.HandleFunc("GET /v1/admin/shops/applications", s.can(perm.ShopsApprove, s.adminApplications))
	mux.HandleFunc("GET /v1/admin/shops/applications/waiting", s.requireAdmin(s.adminApplicationsWaiting))
	mux.HandleFunc("GET /v1/admin/shops/applications/{id}/checks", s.can(perm.ShopsApprove, s.adminApplicationChecks))
	mux.HandleFunc("POST /v1/admin/shops/applications/{id}/reply", s.can(perm.ShopsApprove, s.adminReplyApplication))
	mux.HandleFunc("POST /v1/admin/shops/applications/{id}/approve", s.can(perm.ShopsApprove, s.adminApproveApplication))
	mux.HandleFunc("GET /v1/admin/site-applications", s.can(perm.ShopsApprove, s.adminSiteApplications))
	mux.HandleFunc("GET /v1/admin/site-applications/{id}/checks", s.can(perm.ShopsApprove, s.adminSiteApplicationChecks))
	mux.HandleFunc("GET /v1/admin/site-applications/{id}/contact", s.can(perm.ShopsApprove, s.can(perm.CustomersPhone, s.adminSiteApplicationContact)))
	mux.HandleFunc("POST /v1/admin/site-applications/{id}", s.can(perm.ShopsApprove, s.adminSaveSiteApplication))
	mux.HandleFunc("POST /v1/admin/site-applications/{id}/invite", s.can(perm.ShopsApprove, s.adminInviteSiteApplication))
	mux.HandleFunc("GET /v1/admin/link-names", s.can(perm.ContentEdit, s.adminLinkNames))
	mux.HandleFunc("POST /v1/admin/link-names", s.can(perm.ContentEdit, s.adminAddLinkName))
	mux.HandleFunc("GET /v1/admin/link-names/check", s.requireAdmin(s.adminCheckLinkName))
	mux.HandleFunc("DELETE /v1/admin/link-names/{name}", s.can(perm.ContentEdit, s.adminDeleteLinkName))
	mux.HandleFunc("GET /v1/admin/seo", s.can(perm.ContentEdit, s.adminSEO))
	mux.HandleFunc("PUT /v1/admin/seo", s.can(perm.ContentEdit, s.adminSaveSEO))
	mux.HandleFunc("GET /v1/admin/areas", s.requireAdmin(s.adminAreas))
	mux.HandleFunc("POST /v1/admin/areas", s.can(perm.ContentEdit, s.adminSaveArea))
	mux.HandleFunc("PATCH /v1/admin/areas/{id}", s.can(perm.ContentEdit, s.adminSaveArea))
	mux.HandleFunc("DELETE /v1/admin/areas/{id}", s.can(perm.ContentEdit, s.adminDeleteArea))
	mux.HandleFunc("GET /v1/admin/provinces", s.requireAdmin(s.adminProvinces))
	mux.HandleFunc("GET /v1/admin/branches", s.can(perm.ShopsView, s.adminBranches))
	mux.HandleFunc("POST /v1/admin/places", s.can(perm.ContentEdit, s.adminSavePlace))
	mux.HandleFunc("PATCH /v1/admin/places/{id}", s.can(perm.ContentEdit, s.adminSavePlace))
	mux.HandleFunc("DELETE /v1/admin/places/{id}", s.can(perm.ContentEdit, s.adminDeletePlace))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/branches", s.can(perm.ShopsEdit, s.adminSaveBranch))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{ws}/branches/{id}", s.can(perm.ShopsEdit, s.adminSaveBranch))
	mux.HandleFunc("DELETE /v1/admin/workspaces/{ws}/branches/{id}", s.can(perm.ShopsEdit, s.adminDeleteBranch))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/branches/{id}/reset-code", s.can(perm.ShopsEdit, s.adminResetBranchCode))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/branches/{id}/pause", s.can(perm.ShopsEdit, s.adminPauseBranch))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/act-as", s.can(perm.ShopsActAs, s.adminActAs))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/help", s.can(perm.ShopsView, s.adminShopHelp))
	mux.HandleFunc("GET /v1/admin/usage", s.can(perm.ShopsView, s.adminUsage))
	mux.HandleFunc("POST /v1/admin/usage/reviews", s.can(perm.ShopsEdit, s.adminCloseReview))
	mux.HandleFunc("GET /v1/admin/coupons", s.can(perm.CampaignsView, s.adminAllCoupons))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/coupons", s.can(perm.CampaignsView, s.adminShopCoupons))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/campaigns/{id}/word", s.can(perm.CampaignsView, s.adminTryWord))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/campaigns/{id}/words", s.can(perm.CampaignsEdit, s.adminChangeWord))
	mux.HandleFunc("GET /v1/admin/screens", s.can(perm.ScreensManage, s.adminScreens))
	mux.HandleFunc("POST /v1/admin/screens", s.can(perm.ScreensManage, s.adminCreateScreen))
	mux.HandleFunc("DELETE /v1/admin/screens/{id}", s.can(perm.ScreensManage, s.adminRevokeScreen))
	// The executive dashboard: a signed-in admin, or a TV with a screen link.
	mux.HandleFunc("POST /v1/admin/dashboard/open", s.openScreen)
	mux.HandleFunc("GET /v1/admin/dashboard/now", s.requireScreen(s.dashNow))
	mux.HandleFunc("GET /v1/admin/dashboard/app", s.requireScreen(s.dashApp))
	mux.HandleFunc("GET /v1/admin/dashboard/redeemed", s.requireScreen(s.dashRedeemed))
	mux.HandleFunc("GET /v1/admin/dashboard/campaigns/{id}", s.requireScreen(s.dashCampaign))
	mux.HandleFunc("GET /v1/admin/dashboard/word", s.requireScreen(s.dashWord))
	mux.HandleFunc("POST /v1/admin/workspaces/{ws}/claims/{claim}/redeem", s.can(perm.ClaimsRedeem, s.adminSetRedeemed))
	mux.HandleFunc("GET /v1/admin/workspaces/{ws}/claims/{claim}/events", s.can(perm.ClaimsView, s.adminRedeemEvents))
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
