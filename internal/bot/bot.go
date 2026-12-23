package bot

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/CJProdz/Grok-test-repo/internal/commands"
	"github.com/bwmarrin/discordgo"
)

type GuildInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Status struct {
	State      string      `json:"state"`
	Username   string      `json:"username"`
	UserID     string      `json:"user_id"`
	Guilds     []GuildInfo `json:"guilds"`
	GuildCount int         `json:"guild_count"`
	UptimeSec  int64       `json:"uptime_seconds"`
	LatencyMS  int64       `json:"latency_ms"`
	Error      string      `json:"error"`
}

// Manager owns the Discord session lifecycle so the dashboard can start, stop, and restart it.
type Manager struct {
	mu        sync.Mutex
	session   *discordgo.Session
	startedAt time.Time
	state     string
	lastError string
	username  string
	userID    string
}

func NewManager() *Manager {
	return &Manager{state: "offline"}
}

func (m *Manager) Start(token string) error {
	m.mu.Lock()
	if m.session != nil || m.state == "starting" {
		m.mu.Unlock()
		return fmt.Errorf("bot is already running")
	}
	if token == "" {
		m.state = "offline"
		m.lastError = "bot token is not set"
		m.mu.Unlock()
		return fmt.Errorf("bot token is not set")
	}
	m.state = "starting"
	m.lastError = ""
	m.mu.Unlock()

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		m.setOffline(err.Error())
		return err
	}
	session.Identify.Intents = discordgo.IntentsGuilds
	session.AddHandler(m.onReady)
	session.AddHandler(m.onDisconnect)
	session.AddHandler(onInteraction)

	m.mu.Lock()
	if m.state != "starting" {
		m.mu.Unlock()
		_ = session.Close()
		return fmt.Errorf("bot start was cancelled")
	}
	m.session = session
	m.startedAt = time.Now()
	m.mu.Unlock()

	if err := session.Open(); err != nil {
		msg := err.Error()
		if strings.Contains(msg, "Authentication failed") {
			msg = "Discord rejected the bot token"
		}
		m.Stop()
		m.setOffline(msg)
		return fmt.Errorf("connect to Discord: %s", msg)
	}
	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	session := m.session
	m.session = nil
	m.startedAt = time.Time{}
	m.state = "offline"
	m.lastError = ""
	m.username = ""
	m.userID = ""
	m.mu.Unlock()
	if session != nil {
		_ = session.Close()
	}
}

func (m *Manager) Restart(token string) error {
	m.Stop()
	return m.Start(token)
}

func (m *Manager) ClearError() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastError = ""
}

func (m *Manager) setOffline(errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.session = nil
	m.startedAt = time.Time{}
	m.state = "offline"
	m.lastError = errMsg
	m.username = ""
	m.userID = ""
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	status := Status{
		State:    m.state,
		Username: m.username,
		UserID:   m.userID,
		Guilds:   []GuildInfo{},
		Error:    m.lastError,
	}
	if m.session == nil || m.state != "online" {
		return status
	}

	status.LatencyMS = m.session.HeartbeatLatency().Milliseconds()
	if !m.startedAt.IsZero() {
		status.UptimeSec = int64(time.Since(m.startedAt).Seconds())
	}
	if m.session.State != nil {
		if m.session.State.User != nil {
			status.Username = displayName(m.session.State.User)
			status.UserID = m.session.State.User.ID
		}
		for _, guild := range m.session.State.Guilds {
			if guild == nil {
				continue
			}
			status.Guilds = append(status.Guilds, GuildInfo{ID: guild.ID, Name: guild.Name})
		}
	}
	status.GuildCount = len(status.Guilds)
	return status
}

func (m *Manager) onReady(s *discordgo.Session, r *discordgo.Ready) {
	m.mu.Lock()
	if m.session != s {
		m.mu.Unlock()
		return
	}
	m.state = "online"
	m.lastError = ""
	if r.User != nil {
		m.username = displayName(r.User)
		m.userID = r.User.ID
	}
	m.mu.Unlock()

	if err := registerCommands(s); err != nil {
		log.Printf("failed to register slash commands: %v", err)
		m.mu.Lock()
		m.lastError = "connected, but slash command registration failed: " + err.Error()
		m.mu.Unlock()
	}
}

func (m *Manager) onDisconnect(s *discordgo.Session, d *discordgo.Disconnect) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session == s && m.state == "online" {
		m.state = "starting"
	}
}

func onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	cmd, ok := commands.ByName(i.ApplicationCommandData().Name)
	if !ok || cmd.Handle == nil {
		return
	}
	cmd.Handle(s, i)
}

func registerCommands(s *discordgo.Session) error {
	if s.State == nil || s.State.User == nil {
		return fmt.Errorf("bot user is not available yet")
	}
	appID := s.State.User.ID
	wanted := commands.Specs()
	wantedNames := map[string]struct{}{}
	for _, spec := range wanted {
		wantedNames[spec.Name] = struct{}{}
	}

	existing, err := s.ApplicationCommands(appID, "")
	if err != nil {
		return err
	}
	for _, spec := range wanted {
		if _, err := s.ApplicationCommandCreate(appID, "", spec); err != nil {
			return fmt.Errorf("register /%s: %w", spec.Name, err)
		}
	}
	for _, cmd := range existing {
		if _, keep := wantedNames[cmd.Name]; keep {
			continue
		}
		if err := s.ApplicationCommandDelete(appID, "", cmd.ID); err != nil {
			return fmt.Errorf("remove leftover command /%s: %w", cmd.Name, err)
		}
	}
	return nil
}

func displayName(u *discordgo.User) string {
	if u == nil {
		return ""
	}
	if u.Discriminator != "" && u.Discriminator != "0" {
		return u.Username + "#" + u.Discriminator
	}
	return u.Username
}
