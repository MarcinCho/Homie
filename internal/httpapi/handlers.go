package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"mealplan/internal/auth"
	"mealplan/internal/config"
	"mealplan/internal/domain"
)

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "request body too large")
			return false
		}
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return false
	}
	return true
}

func (s *Server) isTrustedProxy(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, pfx := range s.cfg.TrustedProxies {
		if pfx.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	remote, err := netip.ParseAddr(host)
	if err != nil || !s.isTrustedProxy(remote) {
		return host
	}
	xffVals := r.Header.Values("X-Forwarded-For")
	if len(xffVals) == 0 {
		return host
	}
	for h := len(xffVals) - 1; h >= 0; h-- {
		parts := strings.Split(xffVals[h], ",")
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if cand == "" {
				continue
			}
			addr, err := netip.ParseAddr(cand)
			if err != nil {
				continue
			}
			addr = addr.Unmap()
			if !s.isTrustedProxy(addr) {
				return addr.String()
			}
		}
	}
	return host
}

func (s *Server) setSession(w http.ResponseWriter, g auth.SessionGrant) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: g.Token, Path: "/", Expires: g.ExpiresAt,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: g.CSRFToken, Path: "/", Expires: g.ExpiresAt,
		HttpOnly: false, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
}

func (s *Server) clearSession(w http.ResponseWriter) {
	for _, name := range []string{sessionCookie, csrfCookie} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1,
			HttpOnly: name == sessionCookie, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	need, err := s.auth.SetupRequired(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Anything but an explicit "open" reports closed — the zero-value config (bare test setups)
	// must not advertise a sign-up link, matching the config.Load default.
	reg := s.cfg.Registration
	if reg != config.RegistrationOpen {
		reg = config.RegistrationClosed
	}
	writeJSON(w, http.StatusOK, map[string]any{"setupRequired": need, "mode": string(s.cfg.Mode), "registration": string(reg)})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.publicLimit.allow("setup:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	var in struct {
		HouseholdName string `json:"householdName"`
		Login         string `json:"login"`
		Password      string `json:"password"`
		DisplayName   string `json:"displayName"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, err := s.auth.Setup(r.Context(), auth.SetupInput{
		HouseholdName: in.HouseholdName, Login: in.Login, Password: in.Password, DisplayName: in.DisplayName})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSession(w, g)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, err := s.auth.Login(r.Context(), in.Login, in.Password, s.clientIP(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSession(w, g)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.auth.Logout(r.Context(), c.Value); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func writeMe(w http.ResponseWriter, p auth.Principal) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      map[string]string{"id": p.UserID, "login": p.Login, "displayName": p.DisplayName},
		"household": map[string]string{"id": p.HouseholdID, "name": p.HouseholdName},
		"role":      string(p.Role),
		"csrfToken": p.CSRFToken,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeMe(w, principalFrom(r))
}

func (s *Server) handleMeAccount(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"login":       p.Login,
		"displayName": p.DisplayName,
		"isAdmin":     p.Role == domain.RoleAdmin,
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.registerLimit.allow("register:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	var in struct {
		Login         string `json:"login"`
		Password      string `json:"password"`
		HouseholdName string `json:"householdName"`
		DisplayName   string `json:"displayName"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.auth.Register(r.Context(), auth.SetupInput{
		Login:         in.Login,
		Password:      in.Password,
		HouseholdName: in.HouseholdName,
		DisplayName:   in.DisplayName,
	}, ""); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "verification_sent"})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.publicLimit.allow("register-verify:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, p, err := s.auth.VerifyRegistration(r.Context(), in.Token)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSession(w, g)
	writeMe(w, p)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.auth.ChangePassword(r.Context(), principalFrom(r), in.CurrentPassword, in.NewPassword); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.auth.DeleteAccount(r.Context(), principalFrom(r), in.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	s.clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleForgot(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.forgotLimit.allow("forgot:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	var in struct {
		Login string `json:"login"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.auth.ForgotPassword(r.Context(), in.Login, ""); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "reset_sent"})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.publicLimit.allow("password-reset:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	var in struct {
		Token       string `json:"token"`
		NewPassword string `json:"newPassword"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.auth.ResetPassword(r.Context(), in.Token, in.NewPassword); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type inviteDTO struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	role := domain.Role(in.Role)
	if in.Role == "" {
		role = domain.RoleMember
	}
	raw, inv, err := s.auth.CreateInvite(r.Context(), principalFrom(r), role)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": inv.ID, "token": raw, "role": string(inv.Role), "expiresAt": inv.ExpiresAt, "path": "/invite/" + raw,
	})
}

func (s *Server) handleListInvites(w http.ResponseWriter, r *http.Request) {
	list, err := s.auth.ListInvites(r.Context(), principalFrom(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]inviteDTO, 0, len(list))
	for _, inv := range list {
		out = append(out, inviteDTO{ID: inv.ID, Role: string(inv.Role), ExpiresAt: inv.ExpiresAt})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.RevokeInvite(r.Context(), principalFrom(r), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleInviteInfo(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.publicLimit.allow("invite-info:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	info, err := s.auth.InviteInfo(r.Context(), r.PathValue("token"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"householdName": info.HouseholdName, "role": string(info.Role), "expiresAt": info.ExpiresAt,
	})
}

func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.publicLimit.allow("invite-accept:" + s.clientIP(r)); !ok {
		s.fail(w, r, &auth.RateLimitedError{RetryAfter: retry})
		return
	}
	var in struct {
		Login       string `json:"login"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, err := s.auth.AcceptInvite(r.Context(), r.PathValue("token"),
		auth.AcceptInput{Login: in.Login, Password: in.Password, DisplayName: in.DisplayName})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSession(w, g)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request) {
	members, err := s.auth.Members(r.Context(), principalFrom(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]string, 0, len(members))
	for _, m := range members {
		out = append(out, map[string]string{
			"id": m.User.ID, "login": m.User.Login, "displayName": m.User.DisplayName, "role": string(m.Role),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleChangeRole(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.auth.ChangeRole(r.Context(), principalFrom(r), r.PathValue("id"), domain.Role(in.Role)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.RemoveMember(r.Context(), principalFrom(r), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
