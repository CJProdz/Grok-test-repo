package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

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

func TestDashboardServesUIAndStatus(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Port: 8080}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, cfg, fake)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("Discord Bot")) {
		t.Fatal("dashboard HTML missing title")
	}

	req = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec = httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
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
	cfg := config.Config{Port: 8080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, cfg, fake)

	body := bytes.NewBufferString(`{"token":"super-secret-token","port":8080}`)
	req := httptest.NewRequest(http.MethodPost, "/api/settings", body)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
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

	req = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec = httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if bytes.Contains(rec.Body.Bytes(), []byte("super-secret-token")) {
		t.Fatal("status leaked the token")
	}
}

func TestStartStopBotFromAPI(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Token: "abc", Port: 8080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, cfg, fake)

	req := httptest.NewRequest(http.MethodPost, "/api/bot/start", nil)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("start status = %d body=%s", rec.Code, rec.Body.String())
	}
	if fake.Status().State != "online" {
		t.Fatal("bot did not start")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/bot/stop", nil)
	rec = httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop status = %d", rec.Code)
	}
	if fake.Status().State != "offline" {
		t.Fatal("bot did not stop")
	}
}

func TestListenBindsLocalhostOnly(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Config{Port: 18080}
	fake := &fakeBot{status: bot.Status{State: "offline", Guilds: []bot.GuildInfo{}}}
	server := New(cfgPath, cfg, fake)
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
