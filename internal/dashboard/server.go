package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/CJProdz/Grok-test-repo/internal/auth"
	"github.com/CJProdz/Grok-test-repo/internal/bot"
	"github.com/CJProdz/Grok-test-repo/internal/config"
	"github.com/CJProdz/Grok-test-repo/web"
)

const (
	sessionCookie = "dashboard_session"
	csrfCookie    = "dashboard_csrf"
	csrfHeader    = "X-CSRF-Token"
)

type BotController interface {
	Status() bot.Status
	Start(token string) error
	Stop()
	Restart(token string) error
	ClearError()
}

type Server struct {
	mu              sync.Mutex
	cfgPath         string
	cfg             config.Config
	diskToken       string
	tokenFromEnv    bool
	passwordFromEnv bool
	passwordHash    string
	bot             BotController
	sessions        *auth.Store
	httpServer      *http.Server
	listener        net.Listener
}

func New(cfgPath string, rt config.Runtime, controller BotController) *Server {
	s := &Server{
		cfgPath:         cfgPath,
		cfg:             rt.Config,
		diskToken:       rt.DiskToken,
		tokenFromEnv:    rt.TokenFromEnv,
		passwordFromEnv: rt.PasswordFromEnv,
		passwordHash:    rt.PasswordHash,
		bot:             controller,
		sessions:        auth.NewStore(),
	}
	if rt.PasswordFromEnv {
		hash, err := auth.HashPassword(rt.EnvPassword)
		if err == nil {
			s.passwordHash = hash
		}
	}
	return s
}

func (s *Server) Config() config.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Server) PasswordConfigured() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.passwordHash != ""
}

func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.urlLocked()
}

func (s *Server) urlLocked() string {
	host := s.cfg.Host
	if host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("http://%s", net.JoinHostPort(host, fmt.Sprintf("%d", s.cfg.Port)))
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cfg.LoopbackOnly() && s.passwordHash == "" {
		return fmt.Errorf("dashboard password is required when binding to %s; set %s or configure a password first", s.cfg.Host, config.EnvPassword)
	}
	return s.startLocked()
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	server := s.httpServer
	s.httpServer = nil
	s.listener = nil
	s.mu.Unlock()
	if server == nil {
		return nil
	}
	return server.Shutdown(ctx)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, err := fs.Sub(web.Files, ".")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))
	mux.HandleFunc("/api/auth", s.handleAuth)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/logout", s.handleLogout)
	mux.HandleFunc("/api/setup", s.handleSetup)
	mux.HandleFunc("/api/password", s.handlePassword)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/bot/start", s.handleStart)
	mux.HandleFunc("/api/bot/stop", s.handleStop)
	mux.HandleFunc("/api/bot/restart", s.handleRestart)
	return s.withSecurity(mux)
}

func (s *Server) startLocked() error {
	addr := s.cfg.ListenAddr()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	server := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.listener = ln
	s.httpServer = server
	go func() {
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("dashboard server error: %v", err)
		}
	}()
	return nil
}

func (s *Server) withSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.ensureCSRFCookie(w, r)
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			if !s.validCSRF(r) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid CSRF token"})
				return
			}
		}
		if s.requiresAuth(r) && !s.authenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requiresAuth(r *http.Request) bool {
	if !s.authEnabled() {
		return false
	}
	path := r.URL.Path
	if path == "/api/auth" || path == "/api/login" || path == "/api/setup" {
		return false
	}
	if strings.HasPrefix(path, "/api/") {
		return true
	}
	return false
}

func (s *Server) authEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.passwordHash != ""
}

func (s *Server) authenticated(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	_, ok := s.sessions.Get(cookie.Value)
	return ok
}

func (s *Server) ensureCSRFCookie(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(csrfCookie); err == nil && cookie.Value != "" {
		return
	}
	token, err := auth.RandomToken()
	if err != nil {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cookieSecure(r),
	})
	r.AddCookie(&http.Cookie{Name: csrfCookie, Value: token})
}

func (s *Server) validCSRF(r *http.Request) bool {
	cookie, err := r.Cookie(csrfCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	header := r.Header.Get(csrfHeader)
	if header == "" {
		return false
	}
	return subtleEqual(cookie.Value, header)
}

func (s *Server) cookieSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	s.mu.Lock()
	trust := s.cfg.TrustProxy
	s.mu.Unlock()
	if !trust {
		return false
	}
	proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
	return proto == "https"
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	csrf := ""
	if cookie, err := r.Cookie(csrfCookie); err == nil {
		csrf = cookie.Value
	}
	s.mu.Lock()
	authRequired := s.passwordHash != ""
	setupRequired := s.passwordHash == "" && !s.cfg.LoopbackOnly()
	passwordFromEnv := s.passwordFromEnv
	loopback := s.cfg.LoopbackOnly()
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"auth_required":     authRequired,
		"authenticated":     !authRequired || s.authenticated(r),
		"setup_required":    setupRequired,
		"password_from_env": passwordFromEnv,
		"loopback_only":     loopback,
		"csrf_token":        csrf,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ip := clientIP(r, s.trustProxy())
	if !s.sessions.AllowLogin(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts, try again later"})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	s.mu.Lock()
	hash := s.passwordHash
	s.mu.Unlock()
	if hash == "" || !auth.CheckPassword(hash, req.Password) {
		s.sessions.RecordLoginFailure(ip)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid password"})
		return
	}
	s.sessions.ClearLoginFailures(ip)
	id, _, err := s.sessions.Create()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cookieSecure(r),
		MaxAge:   86400,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cookieSecure(r),
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	if s.passwordFromEnv {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password is set via environment"})
		return
	}
	if s.passwordHash != "" {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password is already configured"})
		return
	}
	s.mu.Unlock()

	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if err := s.setPassword(req.Password); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	id, _, err := s.sessions.Create()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create session"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cookieSecure(r),
		MaxAge:   86400,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	if s.passwordFromEnv {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password is set via environment"})
		return
	}
	currentHash := s.passwordHash
	s.mu.Unlock()

	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if currentHash != "" && !auth.CheckPassword(currentHash, req.Current) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "current password is incorrect"})
		return
	}
	if err := s.setPassword(req.New); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) setPassword(password string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.persistableConfigLocked()
	next.PasswordHash = hash
	if err := config.Save(s.cfgPath, next); err != nil {
		return err
	}
	s.passwordHash = hash
	s.cfg.PasswordHash = hash
	return nil
}

func (s *Server) persistableConfigLocked() config.Config {
	cfg := s.cfg
	cfg.Token = s.diskToken
	if s.passwordFromEnv {
		cfg.PasswordHash = ""
	} else {
		cfg.PasswordHash = s.passwordHash
	}
	return cfg
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	cfg := s.cfg
	tokenFromEnv := s.tokenFromEnv
	passwordFromEnv := s.passwordFromEnv
	passwordSet := s.passwordHash != ""
	s.mu.Unlock()

	tokenMasked := cfg.MaskedToken()
	if tokenFromEnv {
		tokenMasked = ""
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"bot": s.bot.Status(),
		"config": map[string]any{
			"host":              cfg.Host,
			"port":              cfg.Port,
			"token_set":         cfg.TokenSet(),
			"token_from_env":    tokenFromEnv,
			"token_masked":      tokenMasked,
			"config_path":       s.cfgPath,
			"trust_proxy":       cfg.TrustProxy,
			"password_set":      passwordSet,
			"password_from_env": passwordFromEnv,
			"auth_required":     passwordSet,
		},
		"dashboard": map[string]any{
			"url":  s.URL(),
			"bind": cfg.ListenAddr(),
		},
	})
}

type settingsRequest struct {
	Token      *string `json:"token"`
	Host       *string `json:"host"`
	Port       *int    `json:"port"`
	TrustProxy *bool   `json:"trust_proxy"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req settingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	s.mu.Lock()
	next := s.cfg
	tokenChanged := false
	bindChanged := false
	if req.Token != nil {
		trimmed := strings.TrimSpace(*req.Token)
		if trimmed != "" {
			if s.tokenFromEnv {
				s.mu.Unlock()
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is set via environment"})
				return
			}
			if trimmed != next.Token {
				next.Token = trimmed
				s.diskToken = trimmed
				tokenChanged = true
			}
		}
	}
	if req.Host != nil {
		host := strings.TrimSpace(*req.Host)
		if host != "" && host != next.Host {
			next.Host = host
			bindChanged = true
		}
	}
	if req.Port != nil && *req.Port != next.Port {
		next.Port = *req.Port
		bindChanged = true
	}
	if req.TrustProxy != nil {
		next.TrustProxy = *req.TrustProxy
	}
	if err := next.Validate(); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !next.LoopbackOnly() && s.passwordHash == "" {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "set a dashboard password before binding to a non-loopback address"})
		return
	}
	persist := next
	persist.Token = s.diskToken
	if s.passwordFromEnv {
		persist.PasswordHash = ""
	} else {
		persist.PasswordHash = s.passwordHash
	}
	if err := config.Save(s.cfgPath, persist); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg = next
	runtimeToken := s.cfg.Token
	s.mu.Unlock()
	if tokenChanged {
		s.bot.ClearError()
	}

	restartBot := tokenChanged && s.bot.Status().State != "offline"
	if restartBot {
		if err := s.bot.Restart(runtimeToken); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error":         "settings saved, but bot restart failed: " + err.Error(),
				"bind_changed":  bindChanged,
				"dashboard_url": s.URL(),
			})
			if bindChanged {
				go s.rebind()
			}
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"bind_changed":  bindChanged,
		"port_changed":  bindChanged,
		"token_changed": tokenChanged,
		"dashboard_url": s.URL(),
	})
	if bindChanged {
		go s.rebind()
	}
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cfg := s.Config()
	if err := s.bot.Start(cfg.Token); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": s.bot.Status()})
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.bot.Stop()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": s.bot.Status()})
}

func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cfg := s.Config()
	if err := s.bot.Restart(cfg.Token); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": s.bot.Status()})
}

func (s *Server) rebind() {
	time.Sleep(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.Shutdown(ctx)

	s.mu.Lock()
	err := s.startLocked()
	addr := s.cfg.ListenAddr()
	s.mu.Unlock()
	if err != nil {
		log.Printf("failed to move dashboard to %s: %v", addr, err)
	} else {
		log.Printf("dashboard listening on %s", addr)
	}
}

func (s *Server) trustProxy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.TrustProxy
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			return strings.TrimSpace(parts[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
