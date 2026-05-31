package monitoring

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBasicAuthMiddleware_ValidAuth(t *testing.T) {
	cfg := AuthConfig{
		Enabled:  true,
		Username: "admin",
		Password: "secret",
	}

	middleware := basicAuthMiddleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	}))

	tests := []struct {
		name       string
		method     string
		authHeader string
		wantStatus int
		wantBody   string
	}{
		{
			name:       "POST with valid auth",
			method:     http.MethodPost,
			authHeader: "Basic " + basicAuth("admin", "secret"),
			wantStatus: http.StatusOK,
			wantBody:   "success",
		},
		{
			name:       "PUT with valid auth",
			method:     http.MethodPut,
			authHeader: "Basic " + basicAuth("admin", "secret"),
			wantStatus: http.StatusOK,
			wantBody:   "success",
		},
		{
			name:       "PATCH with valid auth",
			method:     http.MethodPatch,
			authHeader: "Basic " + basicAuth("admin", "secret"),
			wantStatus: http.StatusOK,
			wantBody:   "success",
		},
		{
			name:       "DELETE with valid auth",
			method:     http.MethodDelete,
			authHeader: "Basic " + basicAuth("admin", "secret"),
			wantStatus: http.StatusOK,
			wantBody:   "success",
		},
		{
			name:       "GET without auth bypasses",
			method:     http.MethodGet,
			authHeader: "",
			wantStatus: http.StatusOK,
			wantBody:   "success",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/v1/checks", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			w := httptest.NewRecorder()

			middleware.ServeHTTP(w, req)

			if status := w.Code; status != tt.wantStatus {
				t.Errorf("status = %v, want %v", status, tt.wantStatus)
			}
			if body := w.Body.String(); body != tt.wantBody {
				t.Errorf("body = %v, want %v", body, tt.wantBody)
			}
		})
	}
}

func TestBasicAuthMiddleware_SensitiveReadsRequireAuth(t *testing.T) {
	cfg := AuthConfig{
		Enabled:  true,
		Username: "admin",
		Password: "secret",
	}

	middleware := basicAuthMiddleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	}))

	tests := []struct {
		name       string
		method     string
		path       string
		authHeader string
		wantStatus int
	}{
		{name: "heartbeat list requires auth", method: http.MethodGet, path: "/api/v1/heartbeats", wantStatus: http.StatusUnauthorized},
		{name: "dashboard list requires auth", method: http.MethodGet, path: "/api/v1/dashboards", wantStatus: http.StatusUnauthorized},
		{name: "dashboard data requires auth", method: http.MethodGet, path: "/api/v1/dashboards/dash-1/data", wantStatus: http.StatusUnauthorized},
		{name: "chat conversations require auth", method: http.MethodGet, path: "/api/v1/chat/conversations", wantStatus: http.StatusUnauthorized},
		{name: "status pages admin list requires auth", method: http.MethodGet, path: "/api/v1/status-pages", wantStatus: http.StatusUnauthorized},
		{name: "maintenance list requires auth", method: http.MethodGet, path: "/api/v1/maintenance", wantStatus: http.StatusUnauthorized},
		{name: "sensitive read accepts valid auth", method: http.MethodGet, path: "/api/v1/dashboards", authHeader: "Basic " + basicAuth("admin", "secret"), wantStatus: http.StatusOK},
		{name: "ordinary read remains public", method: http.MethodGet, path: "/api/v1/checks", wantStatus: http.StatusOK},
		{name: "heartbeat ping GET remains public", method: http.MethodGet, path: "/api/v1/heartbeats/token-123", wantStatus: http.StatusOK},
		{name: "heartbeat ping POST remains public", method: http.MethodPost, path: "/api/v1/heartbeats/token-123", wantStatus: http.StatusOK},
		{name: "public status page remains public", method: http.MethodGet, path: "/status/acme", wantStatus: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			w := httptest.NewRecorder()

			middleware.ServeHTTP(w, req)

			if status := w.Code; status != tt.wantStatus {
				t.Errorf("status = %v, want %v", status, tt.wantStatus)
			}
		})
	}
}

func TestBasicAuthMiddleware_InvalidAuth(t *testing.T) {
	cfg := AuthConfig{
		Enabled:  true,
		Username: "admin",
		Password: "secret",
	}

	middleware := basicAuthMiddleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	}))

	tests := []struct {
		name       string
		method     string
		authHeader string
		wantStatus int
		wantHeader string
	}{
		{
			name:       "POST without auth header",
			method:     http.MethodPost,
			authHeader: "",
			wantStatus: http.StatusUnauthorized,
			wantHeader: `Basic realm="HealthOps"`,
		},
		{
			name:       "POST with wrong username",
			method:     http.MethodPost,
			authHeader: "Basic " + basicAuth("wrong", "secret"),
			wantStatus: http.StatusUnauthorized,
			wantHeader: `Basic realm="HealthOps"`,
		},
		{
			name:       "POST with wrong password",
			method:     http.MethodPost,
			authHeader: "Basic " + basicAuth("admin", "wrong"),
			wantStatus: http.StatusUnauthorized,
			wantHeader: `Basic realm="HealthOps"`,
		},
		{
			name:       "POST with malformed auth",
			method:     http.MethodPost,
			authHeader: "Basic invalidbase64==",
			wantStatus: http.StatusUnauthorized,
			wantHeader: `Basic realm="HealthOps"`,
		},
		{
			name:       "POST with non-Basic auth",
			method:     http.MethodPost,
			authHeader: "Bearer token123",
			wantStatus: http.StatusUnauthorized,
			wantHeader: `Basic realm="HealthOps"`,
		},
		{
			name:       "PUT with wrong credentials",
			method:     http.MethodPut,
			authHeader: "Basic " + basicAuth("user", "pass"),
			wantStatus: http.StatusUnauthorized,
			wantHeader: `Basic realm="HealthOps"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/v1/checks", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			w := httptest.NewRecorder()

			middleware.ServeHTTP(w, req)

			if status := w.Code; status != tt.wantStatus {
				t.Errorf("status = %v, want %v", status, tt.wantStatus)
			}
			if header := w.Header().Get("WWW-Authenticate"); header != tt.wantHeader {
				t.Errorf("WWW-Authenticate = %v, want %v", header, tt.wantHeader)
			}
		})
	}
}

func TestBasicAuthMiddleware_DisabledAuth(t *testing.T) {
	cfg := AuthConfig{
		Enabled: false,
	}

	middleware := basicAuthMiddleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	}))

	tests := []struct {
		name   string
		method string
	}{
		{
			name:   "POST without auth when disabled",
			method: http.MethodPost,
		},
		{
			name:   "PUT without auth when disabled",
			method: http.MethodPut,
		},
		{
			name:   "DELETE without auth when disabled",
			method: http.MethodDelete,
		},
		{
			name:   "GET without auth when disabled",
			method: http.MethodGet,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/v1/checks", nil)
			w := httptest.NewRecorder()

			middleware.ServeHTTP(w, req)

			if status := w.Code; status != http.StatusOK {
				t.Errorf("status = %v, want %v", status, http.StatusOK)
			}
			if body := w.Body.String(); body != "success" {
				t.Errorf("body = %v, want success", body)
			}
		})
	}
}

func TestAuthMiddleware_JWTQueryTokensAreLimitedToSSE(t *testing.T) {
	oldSecret := jwtSecret
	jwtSecret = []byte(strings.Repeat("a", 32))
	defer func() { jwtSecret = oldSecret }()

	token, err := signJWT(JWTClaims{
		UserID:   "admin",
		Username: "admin",
		Role:     RoleAdmin,
		Iat:      time.Now().Unix(),
		Exp:      time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("signJWT: %v", err)
	}

	store := &authTestUserStore{users: map[string]*User{
		"admin": {
			ID:       "admin",
			Username: "admin",
			Role:     RoleAdmin,
			Enabled:  true,
		},
	}}
	middleware := authMiddleware(AuthConfig{Enabled: true}, store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("success"))
	}))

	tests := []struct {
		name       string
		path       string
		headerAuth bool
		wantStatus int
	}{
		{name: "normal API accepts bearer header", path: "/api/v1/checks", headerAuth: true, wantStatus: http.StatusOK},
		{name: "normal API rejects query token", path: "/api/v1/checks?token=" + token, wantStatus: http.StatusUnauthorized},
		{name: "dashboard SSE accepts query token", path: "/api/v1/events?token=" + token, wantStatus: http.StatusOK},
		{name: "mysql SSE accepts query token", path: "/api/v1/mysql/live?token=" + token, wantStatus: http.StatusOK},
		{name: "server SSE accepts query token", path: "/api/v1/servers/linux-1/live?token=" + token, wantStatus: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.headerAuth {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()

			middleware.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tt.wantStatus, w.Body.String())
			}
		})
	}
}

func TestAuthMiddleware_RechecksCurrentUserRole(t *testing.T) {
	oldSecret := jwtSecret
	jwtSecret = []byte(strings.Repeat("b", 32))
	defer func() { jwtSecret = oldSecret }()

	token, err := signJWT(JWTClaims{
		UserID:   "ops-now",
		Username: "ops-now",
		Role:     RoleAdmin,
		Iat:      time.Now().Unix(),
		Exp:      time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("signJWT: %v", err)
	}

	store := &authTestUserStore{users: map[string]*User{
		"ops-now": {
			ID:       "ops-now",
			Username: "ops-now",
			Role:     RoleOps,
			Enabled:  true,
		},
	}}
	middleware := authMiddleware(AuthConfig{Enabled: true}, store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/checks", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	middleware.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestAuthMiddleware_CurrentUserRoleControlsAdminOnlyGET(t *testing.T) {
	oldSecret := jwtSecret
	jwtSecret = []byte(strings.Repeat("c", 32))
	defer func() { jwtSecret = oldSecret }()

	token, err := signJWT(JWTClaims{
		UserID:   "demoted-admin",
		Username: "demoted-admin",
		Role:     RoleAdmin,
		Iat:      time.Now().Unix(),
		Exp:      time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("signJWT: %v", err)
	}

	store := &authTestUserStore{users: map[string]*User{
		"demoted-admin": {
			ID:       "demoted-admin",
			Username: "demoted-admin",
			Role:     RoleOps,
			Enabled:  true,
		},
	}}

	cfg := AuthConfig{Enabled: true, Username: "admin", Password: "secret"}
	middleware := authMiddleware(cfg, store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IsRequestAuthorized(cfg, r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notification-logs", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	middleware.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

type authTestUserStore struct {
	users map[string]*User
}

func (s *authTestUserStore) Authenticate(username, password string) (*User, error) {
	return nil, http.ErrNoCookie
}

func (s *authTestUserStore) IsUsingDefaultCredentials() bool { return false }

func (s *authTestUserStore) List() []User {
	users := make([]User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, *user)
	}
	return users
}

func (s *authTestUserStore) Get(id string) (*User, bool) {
	user, ok := s.users[id]
	if !ok || !user.Enabled {
		return nil, false
	}
	copy := *user
	return &copy, true
}

func (s *authTestUserStore) Create(req CreateUserRequest) (*User, error) {
	return nil, http.ErrNoCookie
}

func (s *authTestUserStore) Update(id string, req UpdateUserRequest) (*User, error) {
	return nil, http.ErrNoCookie
}

func (s *authTestUserStore) Delete(id string) error { return http.ErrNoCookie }

func TestParseBasicAuth(t *testing.T) {
	tests := []struct {
		name     string
		auth     string
		wantUser string
		wantPass string
		wantOK   bool
	}{
		{
			name:     "valid basic auth",
			auth:     "Basic " + basicAuth("admin", "secret"),
			wantUser: "admin",
			wantPass: "secret",
			wantOK:   true,
		},
		{
			name:     "empty string",
			auth:     "",
			wantUser: "",
			wantPass: "",
			wantOK:   false,
		},
		{
			name:     "no Basic prefix",
			auth:     "Bearer token",
			wantUser: "",
			wantPass: "",
			wantOK:   false,
		},
		{
			name:     "invalid base64",
			auth:     "Basic !invalid!",
			wantUser: "",
			wantPass: "",
			wantOK:   false,
		},
		{
			name:     "no colon in credentials",
			auth:     "Basic " + basicAuthEncode("nocolon"),
			wantUser: "",
			wantPass: "",
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, pass, ok := parseBasicAuth(tt.auth)
			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
			if user != tt.wantUser {
				t.Errorf("user = %v, want %v", user, tt.wantUser)
			}
			if pass != tt.wantPass {
				t.Errorf("pass = %v, want %v", pass, tt.wantPass)
			}
		})
	}
}

// Helper function to create basic auth header value
func basicAuth(username, password string) string {
	return basicAuthEncode(username + ":" + password)
}

func basicAuthEncode(s string) string {
	// Simple base64 encoding (this is just for testing, use crypto/base64 in production)
	const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var encoded string
	r := []byte(s)
	for i := 0; i < len(r); i += 3 {
		switch {
		case i+2 < len(r):
			encoded += string(charset[r[i]>>2]) +
				string(charset[(r[i]&0x3)<<4|r[i+1]>>4]) +
				string(charset[(r[i+1]&0xF)<<2|r[i+2]>>6]) +
				string(charset[r[i+2]&0x3F])
		case i+1 < len(r):
			encoded += string(charset[r[i]>>2]) +
				string(charset[(r[i]&0x3)<<4|r[i+1]>>4]) +
				string(charset[(r[i+1]&0xF)<<2]) +
				"="
		default:
			encoded += string(charset[r[i]>>2]) +
				string(charset[(r[i]&0x3)<<4]) +
				"=="
		}
	}
	return encoded
}
