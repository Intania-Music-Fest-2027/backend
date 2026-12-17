package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/httpx"
)

func TestOriginAllowed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		origin  string
		allowed bool
		devOnly bool
	}{
		{"https://intaniamusicfest.intania.org", true, false},
		{"https://www.intaniamusicfest.intania.org", true, true},
		{"https://api-staging.intaniamusicfest.intania.org", true, true},
		{"http://localhost:3000", true, true},
		{"http://localhost:8080", true, true},
		{"http://localhost", false, false},
		{"http://localhost:", false, false},
		{"http://localhost:3000/", false, false},
		{"http://localhost:3000.evil.com", false, false},
		{"https://localhost:3000", false, false},
		{"http://intaniamusicfest.intania.org", false, false},
		{"https://intaniamusicfest.intania.org.evil.com", false, false},
		{"https://evilintaniamusicfest.intania.org", false, false},
		{"https://a.b.intaniamusicfest.intania.org", false, false},
		{"https://intaniamusicfest.intania.org:8443", false, false},
		{"https://intaniamusicfest.intania.org/", false, false},
		{"https://intaniamusicfest.intania.org\n", false, false},
		{"https://INTANIAMUSICFEST.intania.org", false, false},
		{"https://imf-frontend-opal.vercel.app", true, true},
		{"https://evil.vercel.app", false, false},
		{"https://imf-frontend-opal.vercel.app.evil.com", false, false},
		{"https://imf-frontend-opal-x.vercel.app", false, false},
		{"https://ximf-frontend-opal.vercel.app", false, false},
		{"http://imf-frontend-opal.vercel.app", false, false},
		{"https://imf-frontend-opal.vercel.app/", false, false},
		{"https://imf-frontend-opal.vercel.app:443", false, false},
		{"https://IMF-FRONTEND-OPAL.vercel.app", false, false},
		{"https://imf-frontend-git-development-x.vercel.app", false, false},
		{"null", false, false},
		{"", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.origin, func(t *testing.T) {
			t.Parallel()
			if got := httpx.OriginAllowed(tc.origin, false); got != tc.allowed {
				t.Errorf("dev: OriginAllowed(%q) = %v, want %v", tc.origin, got, tc.allowed)
			}
			wantProd := tc.allowed && !tc.devOnly
			if got := httpx.OriginAllowed(tc.origin, true); got != wantProd {
				t.Errorf("prod: OriginAllowed(%q) = %v, want %v", tc.origin, got, wantProd)
			}
		})
	}
}

func TestOriginCheck_Methods(t *testing.T) {
	t.Parallel()
	cases := []struct {
		method  string
		checked bool
	}{
		{http.MethodPost, true},
		{http.MethodPut, true},
		{http.MethodPatch, true},
		{http.MethodDelete, true},
		{http.MethodGet, false},
		{http.MethodHead, false},
		{http.MethodOptions, false},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			t.Parallel()
			called := false
			h := httpx.OriginCheck(true)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}))

			req := httptest.NewRequest(tc.method, "/x", nil)
			req.Header.Set("Origin", "https://evil.example")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if tc.checked && (rec.Code != http.StatusForbidden || called) {
				t.Errorf("disallowed origin: status %d, next called %v, want 403 and not called", rec.Code, called)
			}
			if !tc.checked && (rec.Code != http.StatusNoContent || !called) {
				t.Errorf("disallowed origin: status %d, next called %v, want the request to pass", rec.Code, called)
			}

			called = false
			req = httptest.NewRequest(tc.method, "/x", nil)
			req.Header.Set("Origin", "https://intaniamusicfest.intania.org")
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNoContent || !called {
				t.Errorf("allowed origin: status %d, next called %v, want the request to pass", rec.Code, called)
			}
		})
	}
}
