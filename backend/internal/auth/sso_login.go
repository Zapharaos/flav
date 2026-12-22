package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/auth/roles"
	"github.com/Zapharaos/flav/backend/internal/auth/sso"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// SSOLogin starts the OIDC Authorization Code + PKCE flow for {provider}: it
// generates the CSRF state, nonce and PKCE verifier, stores them in Redis and
// redirects the browser to the identity provider.
//
//	@ID				SSOLogin
//	@Summary		Start an SSO (OIDC) login
//	@Description	Begins the backend-driven OIDC Authorization Code + PKCE flow for {provider}: generates the CSRF state, nonce and PKCE verifier, stores them, then redirects the browser to the identity provider.
//	@Tags			Auth, SSO
//	@Param			provider	path		string	true	"SSO provider key (as configured under auth.sso.providers)"
//	@Success		302			{string}	string					"redirect to the identity provider"
//	@Failure		404			{string}	string					"SSO disabled or unknown provider"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/auth/sso/{provider}/login [get]
func (a *Auth) SSOLogin(w http.ResponseWriter, r *http.Request) {
	if !sso.Enabled() {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	key := chi.URLParam(r, "provider")
	provider, ok := sso.Get(key)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	state, err := sso.RandomToken()
	if err != nil {
		render.Error(w, r, err, "")
		return
	}
	nonce, err := sso.RandomToken()
	if err != nil {
		render.Error(w, r, err, "")
		return
	}
	verifier := sso.NewPKCEVerifier()

	if err := sso.StoreState(r.Context(), state, sso.FlowState{Provider: key, Nonce: nonce, Verifier: verifier}); err != nil {
		render.Error(w, r, err, "")
		return
	}

	http.Redirect(w, r, provider.AuthURL(state, nonce, verifier), http.StatusFound)
}

// SSOCallback handles the redirect back from the identity provider: it validates
// the state, exchanges the code, verifies the ID token, resolves (find/link/JIT)
// the local user, issues our JWT and hands it off to the front-end via a
// one-time code.
//
//	@ID				SSOCallback
//	@Summary		SSO (OIDC) callback
//	@Description	Handles the identity provider redirect: validates the CSRF state, exchanges the code, verifies the ID token, resolves (find/link/JIT) the local user, issues a JWT and redirects to the front-end with a one-time ?code=<ticket> handoff.
//	@Tags			Auth, SSO
//	@Param			provider	path		string	true	"SSO provider key"
//	@Param			code		query		string	true	"authorization code from the IdP"
//	@Param			state		query		string	true	"CSRF state returned by the IdP"
//	@Success		302			{string}	string					"redirect to the front-end with ?code=<ticket>"
//	@Failure		400			{object}	render.ErrorResponse	"missing code or state, or unknown provider"
//	@Failure		401			{string}	string					"invalid or expired state, or code exchange/verification failed"
//	@Failure		403			{string}	string					"email not verified"
//	@Failure		404			{string}	string					"SSO disabled"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/auth/sso/{provider}/callback [get]
func (a *Auth) SSOCallback(w http.ResponseWriter, r *http.Request) {
	if !sso.Enabled() {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	q := r.URL.Query()
	code, state := q.Get("code"), q.Get("state")
	if code == "" || state == "" {
		render.BadRequest(w, r, errors.New("missing code or state"))
		return
	}

	fs, ok, err := sso.PopState(r.Context(), state)
	if err != nil {
		render.Error(w, r, err, "")
		return
	}
	if !ok {
		// Unknown or expired state — likely CSRF or a stale/replayed callback.
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	provider, ok := sso.Get(fs.Provider)
	if !ok {
		render.BadRequest(w, r, errors.New("unknown provider"))
		return
	}

	claims, err := provider.Exchange(r.Context(), code, fs.Verifier, fs.Nonce)
	if err != nil {
		zap.L().Warn("SSO callback: exchange/verify failed", zap.String("provider", fs.Provider), zap.Error(err))
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	// Require a verified email: it is the linking key between SSO and local accounts.
	if claims.Email == "" || !claims.EmailVerified {
		render.Forbidden(w, r, errors.New("email-not-verified"))
		return
	}

	user, linked, err := a.resolveSSOUser(fs.Provider, claims)
	if err != nil {
		zap.L().Error("SSO callback: resolve user", zap.Error(err))
		render.Error(w, r, err, "")
		return
	}
	grant := ssoGrant{Provider: fs.Provider, Subject: claims.Subject, Email: claims.Email}

	// The second factor of a linked account is left to its identity provider. Linking is
	// another matter: an account with two-factor authentication asks for its code first,
	// or the provider would be a way around it.
	var token JwtToken
	challenged := false
	if !linked {
		if token, challenged, err = newLoginChallenge(r.Context(), user.ID, &grant); err != nil {
			render.Error(w, r, err, "SSO callback")
			return
		}
	}
	if !challenged {
		if err := grant.apply(user.ID); err != nil {
			render.Error(w, r, err, "SSO callback")
			return
		}
		if token, err = a.CompleteLogin(r, user); err != nil {
			render.Error(w, r, err, "")
			return
		}
	}

	// Handoff: store the JWT under a one-time code and redirect the browser to
	// the front-end, which exchanges the code for the token (avoids the JWT
	// appearing in URLs / logs / history).
	ticket, err := sso.RandomToken()
	if err != nil {
		render.Error(w, r, err, "")
		return
	}
	answer, err := json.Marshal(token)
	if err != nil {
		render.Error(w, r, err, "")
		return
	}
	if err := sso.StoreTicket(r.Context(), ticket, string(answer)); err != nil {
		render.Error(w, r, err, "")
		return
	}

	http.Redirect(w, r, appendCodeParam(sso.PostLoginRedirect(), ticket), http.StatusFound)
}

type ssoExchangeRequest struct {
	Code string `json:"code"`
}

// ssoGrant is what a verified SSO login gives to the local account.
type ssoGrant struct {
	Provider string `json:"provider"`
	Subject  string `json:"subject"`
	Email    string `json:"email"`
}

// apply links the identity to the account (no-op when it already is).
func (g ssoGrant) apply(userID uuid.UUID) error {
	return users.R().LinkIdentity(userID, g.Provider, g.Subject, g.Email)
}

// SSOExchange swaps a one-time handoff code (from the callback redirect) for the
// issued JWT.
//
//	@ID				SSOExchange
//	@Summary		Exchange an SSO handoff code for a JWT
//	@Description	Swaps the one-time code delivered to the front-end by the callback redirect for the issued JWT (keeps the token out of URLs, logs and history). The first SSO login to an existing account with two-factor authentication answers twoFactorRequired instead: complete it with POST /auth/token/2fa.
//	@Tags			Auth, SSO
//	@Accept			json
//	@Produce		json
//	@Param			request	body		auth.ssoExchangeRequest		true	"one-time handoff code"
//	@Success		200		{object}	auth.JwtToken				"JWT token, or second factor required"
//	@Failure		400		{object}	render.ErrorResponse		"missing code"
//	@Failure		401		{string}	string						"invalid or expired code"
//	@Failure		404		{string}	string						"SSO disabled"
//	@Failure		500		{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/auth/sso/exchange [post]
func (a *Auth) SSOExchange(w http.ResponseWriter, r *http.Request) {
	if !sso.Enabled() {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var req ssoExchangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
		render.BadRequest(w, r, errors.New("missing code"))
		return
	}

	answer, ok, err := sso.PopTicket(r.Context(), req.Code)
	if err != nil {
		render.Error(w, r, err, "")
		return
	}
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var token JwtToken
	if err := json.Unmarshal([]byte(answer), &token); err != nil {
		render.Error(w, r, err, "SSO exchange")
		return
	}
	render.JSON(w, r, token)
}

// resolveSSOUser maps verified OIDC claims to a local user: an already-linked
// identity, otherwise a same-email account (not linked yet: linked is false), otherwise
// a freshly provisioned (JIT) user with the default roles.
func (a *Auth) resolveSSOUser(provider string, claims sso.Claims) (user users.User, linked bool, err error) {
	if u, found, err := users.R().GetUserByIdentity(provider, claims.Subject); err != nil || found {
		return u, found, err
	}
	if u, found, err := users.R().GetByEmail(claims.Email); err != nil || found {
		return u, false, err
	}

	// JIT provisioning.
	first, last := namesFromClaims(claims)
	newUser := users.User{Email: claims.Email, FirstName: first, LastName: last}
	id, err := users.R().CreateSSOUser(newUser, provider, claims.Subject)
	if err != nil {
		return users.User{}, false, err
	}
	newUser.ID = id

	if defaults, err := roles.R().GetDefaultRoles(); err != nil {
		zap.L().Warn("SSO JIT: cannot load default roles", zap.Error(err))
	} else if len(defaults) > 0 {
		ids := make([]uuid.UUID, 0, len(defaults))
		for _, role := range defaults {
			ids = append(ids, role.Id)
		}
		if err := users.R().SetUserRoles(id, ids); err != nil {
			zap.L().Warn("SSO JIT: cannot assign default roles", zap.Error(err))
		}
	}

	return newUser, true, nil
}

// namesFromClaims derives first/last names from OIDC claims, falling back to the
// full name then the email local-part so the NOT NULL first_name is never empty.
func namesFromClaims(c sso.Claims) (first, last string) {
	first, last = c.GivenName, c.FamilyName
	if first == "" {
		if c.Name != "" {
			parts := strings.Fields(c.Name)
			first = parts[0]
			if len(parts) > 1 {
				last = strings.Join(parts[1:], " ")
			}
		} else if at := strings.IndexByte(c.Email, '@'); at > 0 {
			first = c.Email[:at]
		} else {
			first = c.Email
		}
	}
	return first, last
}

// appendCodeParam adds ?code=<code> to a redirect URL, preserving existing query.
func appendCodeParam(raw, code string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Set("code", code)
	u.RawQuery = q.Encode()
	return u.String()
}
