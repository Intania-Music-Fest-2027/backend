package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	googleIssuer  = "https://accounts.google.com"
	googleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	googleTimeout = 10 * time.Second
)

type OIDC interface {
	AuthCodeURL(a AuthRequest) string
	Exchange(ctx context.Context, code string, a AuthRequest) (Claims, error)
}

type AuthRequest struct {
	State        string
	Nonce        string
	Verifier     string
	HostedDomain string
}

type Claims struct {
	Email         string
	EmailVerified bool
	HostedDomain  string
}

type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type Google struct {
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
}

func NewGoogle(ctx context.Context, cfg GoogleConfig) *Google {
	client := &http.Client{Timeout: googleTimeout}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(ctx, client), googleJWKSURL)
	return &Google{
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     google.Endpoint,
			Scopes:       []string{oidc.ScopeOpenID, "email"},
		},
		verifier: oidc.NewVerifier(googleIssuer, keys, &oidc.Config{ClientID: cfg.ClientID}),
		client:   client,
	}
}

func (g *Google) AuthCodeURL(a AuthRequest) string {
	opts := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(a.Verifier),
		oauth2.SetAuthURLParam("nonce", a.Nonce),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	}
	if a.HostedDomain != "" {
		opts = append(opts, oauth2.SetAuthURLParam("hd", a.HostedDomain))
	}
	return g.oauth.AuthCodeURL(a.State, opts...)
}

func (g *Google) Exchange(ctx context.Context, code string, a AuthRequest) (Claims, error) {
	token, err := g.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, g.client), code, oauth2.VerifierOption(a.Verifier))
	if err != nil {
		return Claims{}, fmt.Errorf("exchange code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Claims{}, errors.New("token response has no id_token")
	}
	idToken, err := g.verifier.Verify(ctx, raw)
	if err != nil {
		return Claims{}, fmt.Errorf("verify id token: %w", err)
	}
	if idToken.Nonce != a.Nonce {
		return Claims{}, errors.New("id token nonce does not match")
	}
	var c struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		HostedDomain  string `json:"hd"`
	}
	if err := idToken.Claims(&c); err != nil {
		return Claims{}, fmt.Errorf("read id token claims: %w", err)
	}
	return Claims{Email: c.Email, EmailVerified: c.EmailVerified, HostedDomain: c.HostedDomain}, nil
}
