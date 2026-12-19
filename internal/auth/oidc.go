package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"coverstack/internal/config"
)

// OIDC signs users in through an identity provider: authorization code flow
// with PKCE (S256), state and nonce.
type OIDC struct {
	cfg      config.OIDC
	redirect string
	http     *http.Client

	mu       sync.Mutex
	provider *oidc.Provider // discovered on first use, so an outage does not stop the start-up
}

// OIDCState travels in an encrypted, short-lived cookie from start to callback.
type OIDCState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Link     string `json:"l,omitempty"` // user to link the identity to
	Expires  int64  `json:"e"`
}

type OIDCIdentity struct {
	Subject  string
	Username string
	Groups   []string
}

func NewOIDC(cfg config.OIDC, redirect string) *OIDC {
	return &OIDC{cfg: cfg, redirect: redirect, http: &http.Client{Timeout: 15 * time.Second}}
}

func (o *OIDC) client(ctx context.Context) (*oauth2.Config, *oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		// The provider keeps this context to refresh its signing keys later.
		p, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), o.http), o.cfg.Issuer)
		if err != nil {
			return nil, nil, fmt.Errorf("discovery: %w", err)
		}
		o.provider = p
	}
	return &oauth2.Config{ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, Endpoint: o.provider.Endpoint(), RedirectURL: o.redirect, Scopes: o.cfg.Scopes}, o.provider, nil
}

// Start returns the address of the provider's sign-in page and the state to keep.
func (o *OIDC) Start(ctx context.Context, now time.Time, link string) (string, OIDCState, error) {
	c, _, err := o.client(ctx)
	if err != nil {
		return "", OIDCState{}, err
	}
	st := OIDCState{State: RandomToken(), Nonce: RandomToken(), Verifier: oauth2.GenerateVerifier(), Link: link, Expires: now.Add(10 * time.Minute).Unix()}
	return c.AuthCodeURL(st.State, oidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier)), st, nil
}

// Finish exchanges the code and validates the ID token: signature, issuer,
// audience, expiry and nonce.
func (o *OIDC) Finish(ctx context.Context, now time.Time, st OIDCState, state, code string) (*OIDCIdentity, error) {
	if now.Unix() > st.Expires {
		return nil, errors.New("sign-in took too long")
	}
	if st.State == "" || subtle.ConstantTimeCompare([]byte(st.State), []byte(state)) != 1 {
		return nil, errors.New("state mismatch")
	}
	c, prov, err := o.client(ctx)
	if err != nil {
		return nil, err
	}
	ctx = oidc.ClientContext(ctx, o.http)
	tok, err := c.Exchange(ctx, code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) { // the full error quotes the response
			return nil, fmt.Errorf("token exchange failed: %s", re.ErrorCode)
		}
		return nil, errors.New("token exchange failed")
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return nil, errors.New("no id_token in the answer")
	}
	idt, err := prov.Verifier(&oidc.Config{ClientID: o.cfg.ClientID, Now: func() time.Time { return now }}).Verify(ctx, raw)
	if err != nil {
		return nil, fmt.Errorf("id_token invalid: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(st.Nonce)) != 1 {
		return nil, errors.New("nonce mismatch")
	}
	if idt.Subject == "" {
		return nil, errors.New("no subject")
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return nil, errors.New("claims unreadable")
	}
	// Some providers hand out groups through the userinfo endpoint only.
	if _, has := claims[o.cfg.GroupsClaim]; !has && o.cfg.Restricted() {
		if ui, err := prov.UserInfo(ctx, oauth2.StaticTokenSource(tok)); err == nil && ui.Subject == idt.Subject {
			var more map[string]any
			if ui.Claims(&more) == nil {
				claims[o.cfg.GroupsClaim] = more[o.cfg.GroupsClaim]
			}
		}
	}
	id := &OIDCIdentity{Subject: idt.Subject}
	id.Username, _ = claims["preferred_username"].(string)
	if id.Username == "" {
		id.Username, _ = claims["email"].(string)
	}
	switch g := claims[o.cfg.GroupsClaim].(type) {
	case []any:
		for _, v := range g {
			if s, ok := v.(string); ok {
				id.Groups = append(id.Groups, s)
			}
		}
	case string:
		id.Groups = []string{g}
	}
	return id, nil
}

// Access decides from the groups who may sign in at all, who may create an
// account without an invitation, and who is an admin. Keycloak can send groups
// as a path ("/family"), so a leading slash makes no difference.
func Access(c config.OIDC, groups []string) (signIn, create, admin bool) {
	in := func(wanted []string) bool {
		return slices.ContainsFunc(wanted, func(w string) bool {
			return slices.ContainsFunc(groups, func(g string) bool {
				return strings.TrimPrefix(g, "/") == strings.TrimPrefix(w, "/")
			})
		})
	}
	admin = in(c.AdminGroups)
	everyone := slices.Contains(c.AllowedGroups, "*")
	create = admin || everyone || in(c.AllowedGroups)
	return create || len(c.AllowedGroups) == 0, create, admin
}
