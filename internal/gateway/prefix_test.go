package gateway_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kmpoltorak/routetus/internal/config"
	"github.com/kmpoltorak/routetus/internal/testutil"
)

func prefixRoutes(t *testing.T, backend http.HandlerFunc) http.Handler {
	t.Helper()
	server := httptest.NewServer(backend)
	t.Cleanup(server.Close)
	c := testutil.Config(server.URL)
	c.TrustedProxies = []string{"192.0.2.0/24"} // httptest's client address: trust does not matter here
	c.Routes = []config.Route{
		{ID: "root", Path: "/", Prefix: true, StripPrefix: true, Upstream: "demo", Handlers: []string{}},
		{ID: "kept", Path: "/kept", Prefix: true, Upstream: "demo", Handlers: []string{}},
		{ID: "api", Path: "/api", Prefix: true, StripPrefix: true, Upstream: "demo", Handlers: []string{}},
		{ID: "escaped", Path: "/a é", Prefix: true, StripPrefix: true, Upstream: "demo", Handlers: []string{}},
	}
	return compiled(t, c)
}

func TestForwardedPrefix(t *testing.T) {
	s := prefixRoutes(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %q", r.URL.EscapedPath(), r.Header.Values("X-Forwarded-Prefix"))
	})
	for path, want := range map[string]string{
		"/api":           `/ ["/api"]`,
		"/api/x":         `/x ["/api"]`,
		"/a%20%C3%A9/x":  `/x ["/a%20%C3%A9"]`,
		"/kept/x":        `/kept/x []`,
		"/anything/else": `/anything/else []`,
	} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header["X-Forwarded-Prefix"] = []string{"/spoof", "//example.net"}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != want {
			t.Errorf("%s: %d %s, want %s", path, w.Code, w.Body, want)
		}
	}
}

func TestRedirectsKeepStrippedPrefix(t *testing.T) {
	var location string
	s := prefixRoutes(t, func(w http.ResponseWriter, r *http.Request) {
		if location != "" {
			w.Header().Set("Location", location)
		}
		w.WriteHeader(http.StatusFound)
	})
	for _, tc := range []struct{ path, location, want string }{
		{"/api/x", "/login?next=%2Fx&a=1#top", "/api/login?next=%2Fx&a=1#top"},
		{"/api/x", "/", "/api/"},
		{"/api/x", "/a%2Fb", "/api/a%2Fb"},
		{"/api/x", "/apix", "/api/apix"},
		{"/api/x", "https://Example.com/login", "https://Example.com/api/login"},
		{"/api/x", "https://example.com", "https://example.com/api"},
		{"/a%20%C3%A9/x", "/login", "/a%20%C3%A9/login"},
		// Already on the route.
		{"/api/x", "/api", "/api"},
		{"/api/x", "/api/login", "/api/login"},
		{"/api/x", "https://example.com/api/login", "https://example.com/api/login"},
		{"/api/x", "login", "login"},
		{"/api/x", "?page=2", "?page=2"},
		// Somewhere else, or nothing to change.
		{"/api/x", "https://example.net/login", "https://example.net/login"},
		{"/api/x", "//example.net/login", "//example.net/login"},
		{"/api/x", "http://[broken", "http://[broken"},
		{"/api/x", "", ""},
		{"/kept/x", "/login", "/login"},
		{"/other", "/login", "/login"},
	} {
		location = tc.location
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "http://example.com"+tc.path, nil))
		if got := w.Header().Get("Location"); w.Code != http.StatusFound || got != tc.want {
			t.Errorf("%s, Location %q: %d %q, want %q", tc.path, tc.location, w.Code, got, tc.want)
		}
	}
}
