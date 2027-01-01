package httpapi

import (
	"net/http"

	"coverstack/internal/planner"
)

const (
	smallBody = 256 << 10
	maxUpload = 10 << 20 // one document
)

func (s *Server) routes(mux *http.ServeMux) {
	h := func(pattern string, min access, fn handlerFunc) { s.handle(mux, pattern, min, smallBody, fn) }

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.Ping(r.Context()); err != nil {
			http.Error(w, "db unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})

	// sign-in (public)
	h("GET /api/auth/config", public, s.authConfig)
	h("POST /api/auth/register", public, s.register) // needs the setup token or an invitation
	h("POST /api/auth/login", public, s.login)
	h("POST /api/auth/totp", public, s.loginTOTP)
	h("POST /api/auth/recover", public, s.recoverAccount)
	h("POST /api/auth/logout", public, s.logout)
	h("GET /api/auth/me", public, s.me)
	h("GET /api/auth/oidc/start", public, s.oidcStart)
	h("GET /api/auth/oidc/callback", public, s.oidcCallback)
	h("GET /api/auth/oidc/ticket", public, s.oidcTicket)
	h("POST /api/auth/oidc/unlock", public, s.oidcUnlock)

	// own account
	h("POST /api/me/password", user, s.changePassword)
	h("POST /api/me/recovery-key", user, s.rotateRecoveryKey)
	h("POST /api/me/totp/setup", user, s.totpSetup)
	h("POST /api/me/totp/enable", user, s.totpEnable)
	h("POST /api/me/totp/disable", user, s.totpDisable)
	h("GET /api/me/sessions", user, s.listSessions)
	h("POST /api/me/sessions/revoke", user, s.revokeSessions)
	h("GET /api/me/activity", user, s.activity)
	h("POST /api/me/delete", user, s.deleteAccount)
	h("POST /api/me/oidc/link", user, s.oidcLink)
	h("POST /api/me/oidc/unlink", user, s.oidcUnlink)
	h("GET /api/me/reminder", user, s.getReminder)
	h("PUT /api/me/reminder", user, s.putReminder)
	h("POST /api/me/push", user, s.addDevice)
	h("POST /api/me/push/remove", user, s.removeDevice)
	h("POST /api/me/push/test", user, s.testPush)
	h("POST /api/export", user, s.export)

	// finances
	crud[planner.Contract](s, h, "contracts", "contract", true)
	crud[planner.Plan](s, h, "plans", "plan", true)
	crud[planner.Account](s, h, "accounts", "account", true)
	crud[planner.Budget](s, h, "budgets", "budget", false)
	crud[planner.Spending](s, h, "spendings", "spending", false)
	h("POST /api/contacts", user, s.assignContact)
	h("POST /api/contracts/{id}/move", user, s.move("contract"))
	h("POST /api/plans/{id}/move", user, s.move("plan"))
	h("GET /api/overview", user, s.overview)
	h("GET /api/forecast", user, s.forecast)

	// areas of others, and what several people plan together
	h("GET /api/spaces", user, s.listSpaces)
	h("POST /api/spaces", user, s.createShared)
	h("PATCH /api/spaces/{space}", user, s.updateShared)
	h("DELETE /api/spaces/{space}", user, s.deleteShared)
	h("POST /api/spaces/{space}/accept", user, s.acceptShared)
	h("DELETE /api/spaces/{space}/members/{user}", user, s.removeMember)
	h("GET /api/spaces/{space}/month", user, s.sharedMonth)
	h("POST /api/shares", user, s.share)

	// documents of a contract
	h("GET /api/contracts/{id}/documents", user, s.listDocuments)
	s.handle(mux, "POST /api/contracts/{id}/documents", user, maxUpload, s.uploadDocument)
	h("GET /api/documents/{id}", user, s.downloadDocument)
	h("DELETE /api/documents/{id}", user, s.deleteDocument)

	// user administration: accounts only, admins have no access to anybody's data
	h("GET /api/users", admin, s.listUsers)
	h("PATCH /api/users/{id}", admin, s.updateUser)
	h("DELETE /api/users/{id}", admin, s.deleteUser)
	h("GET /api/invites", admin, s.listInvites)
	h("POST /api/invites", admin, s.createInvite)
	h("DELETE /api/invites/{id}", admin, s.deleteInvite)
}
