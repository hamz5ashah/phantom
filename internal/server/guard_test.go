package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsLocalOrigin(t *testing.T) {
	for o, want := range map[string]bool{
		"http://localhost":                 true,
		"http://localhost:3000":            true,
		"https://localhost:8443":           true,
		"http://127.0.0.1:5173":            true,
		"http://[::1]:3000":                true,
		"tauri://localhost":                true,
		"http://tauri.localhost":           true,
		"app://ghost":                      true,
		"http://localhost.evil.com":        false,
		"http://127.0.0.1.evil.com":        false,
		"http://localhost@evil.com":        false,
		"http://evil.com/http://localhost": false,
		"https://example.com":              false,
		"null":                             false,
		"":                                 false,
	} {
		if got := isLocalOrigin(o); got != want {
			t.Errorf("isLocalOrigin(%q) = %v, want %v", o, got, want)
		}
	}
}

func TestGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	do := func(s *Server, host, origin, method string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/tags", nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.guard(ok).ServeHTTP(w, r)
		return w
	}
	s := &Server{}
	cases := []struct {
		name, host, origin, method string
		code                       int
	}{
		{"no origin (curl)", "127.0.0.1:11435", "", "GET", 200},
		{"local origin", "localhost:11435", "http://localhost:3000", "POST", 200},
		{"preflight", "localhost:11435", "http://localhost:3000", "OPTIONS", 204},
		{"evil origin", "localhost:11435", "https://evil.com", "POST", 403},
		{"lookalike origin", "localhost:11435", "http://localhost.evil.com", "DELETE", 403},
		{"dns rebinding host", "evil.com:11435", "", "GET", 403},
	}
	for _, c := range cases {
		if got := do(s, c.host, c.origin, c.method).Code; got != c.code {
			t.Errorf("%s: got %d, want %d", c.name, got, c.code)
		}
	}
	if w := do(s, "localhost:1", "http://localhost:3000", "GET"); w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Error("missing CORS header for local origin")
	}

	s = &Server{AllowedOrigins: []string{"https://ui.example.com/"}}
	if got := do(s, "localhost:1", "https://ui.example.com", "POST").Code; got != 200 {
		t.Errorf("allow-listed origin: got %d", got)
	}

	lan := &Server{ListenAddr: "0.0.0.0:11435"}
	if got := do(lan, "192.168.1.5:11435", "", "GET").Code; got != 200 {
		t.Errorf("LAN host should be allowed when bound to 0.0.0.0, got %d", got)
	}
}

func TestMonitorStaysLocal(t *testing.T) {
	for _, tc := range []struct {
		addr   string
		status int
	}{
		{"127.0.0.1:11435", http.StatusOK}, {"0.0.0.0:11435", http.StatusForbidden},
	} {
		s := &Server{ListenAddr: tc.addr}
		req := httptest.NewRequest("GET", "http://127.0.0.1:11435/api/monitor", nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("%s returned %d", tc.addr, rec.Code)
		}
	}
}
