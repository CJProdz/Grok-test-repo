package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/CJProdz/Grok-test-repo/internal/auth"
	"github.com/CJProdz/Grok-test-repo/internal/bot"
	"github.com/CJProdz/Grok-test-repo/internal/config"
)

type fakeBot struct {
	mu     sync.Mutex
	status bot.Status
	token  string
}

func (f *fakeBot) Status() bot.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeBot) Start(token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if token == "" {
		return errString("bot token is not set")
	}
	f.token = token
	f.status = bot.Status{State: "online", Username: "TestBot", Guilds: []bot.GuildInfo{}, LatencyMS: 12}
	return nil
}

func (f *fakeBot) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}
}

func (f *fakeBot) Restart(token string) error {
	f.Stop()
	return f.Start(token)
}

func (f *fakeBot) ClearError() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status.Error = ""
}

type errString string

func (e errString) Error() string { return string(e) }

func runtimeFrom(cfg config.Config) config.Runtime {
	if cfg.Host == "" {
		cfg.Host = config.DefaultHost
	}
	return config.Runtime{Config: cfg, DiskToken: cfg.Token}
}

type testClient struct {
	handler http.Handler
	csrf    string
	cookies []*http.Cookie
}

func newTestClient(t *testing.T, handler http.Handler) *testClient {
	t.Helper()
	c := &testClient{handler: handler}
	req := httptest.NewRequest(http.MethodGet, "/api/auth", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/auth status = %d", rec.Code)
	}
	c.cookies = rec.Result().Cookies()
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if token, ok := payload["csrf_token"].(string); ok {
		c.csrf = token
	}
	return c
}

func (c *testClient) do(method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	if method != http.MethodGet {
		req.Header.Set(csrfHeader, c.csrf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)
	c.cookies = mergeCookies(c.cookies, rec.Result().Cookies())
	return rec
}

func mergeCookies(existing, incoming []*http.Cookie) []*http.Cookie {
	byName := map[string]*http.Cookie{}
	for _, cookie := range existing {
		byName[cookie.Name] = cookie
	}
	for _, cookie := range incoming {
		if cookie.MaxAge < 0 {
			delete(byName, cookie.Name)
			continue
		}
		byName[cookie.Name] = cookie
	}
	out := make([]*http.Cookie, 0, len(byName))
	for _, cookie := range byName {
		out = append(out, cookie)
	}
	return out
}

func TestDashboardServesUIAndStatus(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Host: config.DefaultHost, Port: 8080}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	client := newTestClient(t, server.Handler())

	rec := client.do(http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("Discord Bot")) {
		t.Fatal("dashboard HTML missing title")
	}

	rec = client.do(http.MethodGet, "/api/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/status status = %d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	cfgPayload := payload["config"].(map[string]any)
	if cfgPayload["token_set"].(bool) {
		t.Fatal("token should not be set")
	}
}

func TestSettingsSaveTokenWithoutEchoingIt(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Host: config.DefaultHost, Port: 8080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	client := newTestClient(t, server.Handler())

	rec := client.do(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"token":"super-secret-token","port":8080}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("super-secret-token")) {
		t.Fatal("response leaked the token")
	}

	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Token != "super-secret-token" {
		t.Fatalf("saved token = %q", loaded.Token)
	}

	rec = client.do(http.MethodGet, "/api/status", nil)
	if bytes.Contains(rec.Body.Bytes(), []byte("super-secret-token")) {
		t.Fatal("status leaked the token")
	}
}

func TestEnvTokenIsNotWrittenToDisk(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Token: "disk-token", Host: config.DefaultHost, Port: 8080}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	rt := runtimeFrom(cfg)
	rt.Token = "env-secret-token"
	rt.TokenFromEnv = true
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, rt, fake)
	client := newTestClient(t, server.Handler())

	rec := client.do(http.MethodGet, "/api/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("env-secret-token")) {
		t.Fatal("status leaked env token")
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"token_from_env":true`)) {
		t.Fatalf("expected token_from_env, body=%s", rec.Body.String())
	}

	rec = client.do(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"port":8080}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("save settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("env-secret-token")) {
		t.Fatal("env token was written to disk")
	}
	if !bytes.Contains(data, []byte("disk-token")) {
		t.Fatal("disk token should remain unchanged")
	}

	rec = client.do(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"token":"another-token","port":8080}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected env token update to be rejected, status=%d", rec.Code)
	}
}

func TestStartStopBotFromAPI(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Token: "abc", Host: config.DefaultHost, Port: 8080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	client := newTestClient(t, server.Handler())

	rec := client.do(http.MethodPost, "/api/bot/start", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("start status = %d body=%s", rec.Code, rec.Body.String())
	}
	if fake.Status().State != "online" {
		t.Fatal("bot did not start")
	}

	rec = client.do(http.MethodPost, "/api/bot/stop", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop status = %d", rec.Code)
	}
	if fake.Status().State != "offline" {
		t.Fatal("bot did not stop")
	}
}

func TestListenBindsConfiguredHost(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Host: "127.0.0.1", Port: 18080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Shutdown(context.Background())
	})

	resp, err := http.Get("http://127.0.0.1:18080/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestNonLoopbackRequiresPassword(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Host: "0.0.0.0", Port: 18081}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	if err := server.Start(); err == nil {
		_ = server.Shutdown(context.Background())
		t.Fatal("expected start to fail without a password")
	}
}

func TestCSRFRequiredForStateChanges(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Host: config.DefaultHost, Port: 8080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)

	req := httptest.NewRequest(http.MethodPost, "/api/bot/stop", nil)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected CSRF rejection, got %d", rec.Code)
	}
}

func TestLoginProtectsAPIAndSetsSessionCookie(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	hash, err := auth.HashPassword("dashboard-pass")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Host: config.DefaultHost, Port: 8080, PasswordHash: hash}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	client := newTestClient(t, server.Handler())

	rec := client.do(http.MethodGet, "/api/status", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before login, got %d", rec.Code)
	}

	rec = client.do(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"wrong-password"}`))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected invalid password, got %d", rec.Code)
	}

	rec = client.do(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"dashboard-pass"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	var session *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookie {
			session = cookie
		}
	}
	if session == nil || !session.HttpOnly {
		t.Fatal("expected HttpOnly session cookie")
	}

	rec = client.do(http.MethodGet, "/api/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status after login = %d", rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	hash, err := auth.HashPassword("dashboard-pass")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Host: config.DefaultHost, Port: 8080, PasswordHash: hash}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)
	client := newTestClient(t, server.Handler())

	for i := 0; i < 5; i++ {
		rec := client.do(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"nope-nope"}`))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d", i+1, rec.Code)
		}
	}
	rec := client.do(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"dashboard-pass"}`))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected rate limit, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSecureCookieBehindTrustedProxy(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	hash, err := auth.HashPassword("dashboard-pass")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Host: config.DefaultHost, Port: 8080, PasswordHash: hash, TrustProxy: true}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, runtimeFrom(cfg), fake)

	authReq := httptest.NewRequest(http.MethodGet, "/api/auth", nil)
	authReq.Header.Set("X-Forwarded-Proto", "https")
	authRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(authRec, authReq)
	var csrf string
	var cookies []*http.Cookie
	cookies = authRec.Result().Cookies()
	var payload map[string]any
	if err := json.Unmarshal(authRec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	csrf, _ = payload["csrf_token"].(string)

	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"dashboard-pass"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set(csrfHeader, csrf)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	foundSecure := false
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookie && cookie.Secure {
			foundSecure = true
		}
	}
	if !foundSecure {
		t.Fatal("expected Secure session cookie behind trusted HTTPS proxy")
	}
}
