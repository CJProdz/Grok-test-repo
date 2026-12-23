package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/CJProdz/Grok-test-repo/internal/bot"
	"github.com/CJProdz/Grok-test-repo/internal/config"
	"github.com/CJProdz/Grok-test-repo/web"
)

type BotController interface {
	Status() bot.Status
	Start(token string) error
	Stop()
	Restart(token string) error
	ClearError()
}

type Server struct {
	mu         sync.Mutex
	cfgPath    string
	cfg        config.Config
	bot        BotController
	httpServer *http.Server
	listener   net.Listener
}

func New(cfgPath string, cfg config.Config, controller BotController) *Server {
	return &Server{cfgPath: cfgPath, cfg: cfg, bot: controller}
}

func (s *Server) Config() config.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("http://127.0.0.1:%d", s.cfg.Port)
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/bot/start", s.handleStart)
	mux.HandleFunc("/api/bot/stop", s.handleStop)
	mux.HandleFunc("/api/bot/restart", s.handleRestart)
	return mux
}

func (s *Server) startLocked() error {
	addr := fmt.Sprintf("127.0.0.1:%d", s.cfg.Port)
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

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"bot": s.bot.Status(),
		"config": map[string]any{
			"port":         cfg.Port,
			"token_set":    cfg.TokenSet(),
			"token_masked": cfg.MaskedToken(),
			"config_path":  s.cfgPath,
		},
		"dashboard": map[string]any{
			"url": s.URL(),
		},
	})
}

type settingsRequest struct {
	Token *string `json:"token"`
	Port  *int    `json:"port"`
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
	portChanged := false
	if req.Token != nil {
		trimmed := *req.Token
		if trimmed != "" && trimmed != next.Token {
			next.Token = trimmed
			tokenChanged = true
		}
	}
	if req.Port != nil && *req.Port != next.Port {
		next.Port = *req.Port
		portChanged = true
	}
	if err := next.Validate(); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := config.Save(s.cfgPath, next); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg = next
	s.mu.Unlock()
	if tokenChanged {
		s.bot.ClearError()
	}

	restartBot := tokenChanged && s.bot.Status().State != "offline"
	if restartBot {
		if err := s.bot.Restart(next.Token); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error":         "settings saved, but bot restart failed: " + err.Error(),
				"port_changed":  portChanged,
				"dashboard_url": fmt.Sprintf("http://127.0.0.1:%d", next.Port),
			})
			if portChanged {
				go s.rebind(next.Port)
			}
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"port_changed":  portChanged,
		"token_changed": tokenChanged,
		"dashboard_url": fmt.Sprintf("http://127.0.0.1:%d", next.Port),
	})
	if portChanged {
		go s.rebind(next.Port)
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

func (s *Server) rebind(port int) {
	time.Sleep(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.Shutdown(ctx)

	s.mu.Lock()
	s.cfg.Port = port
	err := s.startLocked()
	s.mu.Unlock()
	if err != nil {
		log.Printf("failed to move dashboard to port %d: %v", port, err)
	} else {
		log.Printf("dashboard listening on http://127.0.0.1:%d", port)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
