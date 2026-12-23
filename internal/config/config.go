package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultPort     = 8080
	DefaultHost     = "127.0.0.1"
	DefaultFileName = "config.json"

	EnvToken      = "DISCORD_BOT_TOKEN"
	EnvHost       = "DASHBOARD_HOST"
	EnvPort       = "DASHBOARD_PORT"
	EnvPassword   = "DASHBOARD_PASSWORD"
	EnvTrustProxy = "DASHBOARD_TRUST_PROXY"
)

// Config is persisted next to the executable (or at --config).
// Token and password hashes are never logged.
type Config struct {
	Token        string `json:"token"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	PasswordHash string `json:"password_hash,omitempty"`
	TrustProxy   bool   `json:"trust_proxy,omitempty"`
}

// Runtime is the effective process configuration after flags and environment
// variables are applied. DiskToken is the token stored in config.json and is
// the only token value that may be written back to disk.
type Runtime struct {
	Config
	DiskToken       string
	TokenFromEnv    bool
	PasswordFromEnv bool
	EnvPassword     string
}

func Default() Config {
	return Config{Host: DefaultHost, Port: DefaultPort}
}

func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, got %d", c.Port)
	}
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("host must not be empty")
	}
	if strings.ContainsAny(c.Host, " \t\n/") {
		return fmt.Errorf("host %q is invalid", c.Host)
	}
	return nil
}

func (c Config) TokenSet() bool {
	return strings.TrimSpace(c.Token) != ""
}

func (c Config) MaskedToken() string {
	token := strings.TrimSpace(c.Token)
	if token == "" {
		return ""
	}
	if len(token) <= 4 {
		return "****"
	}
	return strings.Repeat("*", 12) + token[len(token)-4:]
}

func (c Config) LoopbackOnly() bool {
	return IsLoopbackHost(c.Host)
}

func (c Config) ListenAddr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func IsLoopbackHost(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ResolvePath picks the config file path.
// Order: explicit flag, existing file in cwd, existing file next to the executable,
// otherwise a new file next to the executable (or cwd if the executable path is unknown).
func ResolvePath(explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return filepath.Abs(explicit)
	}

	cwdCandidate := DefaultFileName
	if fileExists(cwdCandidate) {
		return filepath.Abs(cwdCandidate)
	}

	exeDir, err := executableDir()
	if err == nil {
		exeCandidate := filepath.Join(exeDir, DefaultFileName)
		if fileExists(exeCandidate) {
			return exeCandidate, nil
		}
		return exeCandidate, nil
	}

	return filepath.Abs(cwdCandidate)
}

func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), fmt.Errorf("parse config: %w", err)
	}
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = DefaultHost
	}
	if err := cfg.Validate(); err != nil {
		return Default(), err
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.Host = strings.TrimSpace(cfg.Host)
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.Host = strings.TrimSpace(cfg.Host)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

// ApplyOverrides merges flags and environment variables onto a loaded config.
// Precedence is flag, then environment, then config file, then defaults.
func ApplyOverrides(cfg Config, hostFlag string, portFlag int, trustProxyFlag bool) Runtime {
	rt := Runtime{Config: cfg, DiskToken: cfg.Token}

	if envHost := strings.TrimSpace(os.Getenv(EnvHost)); envHost != "" {
		rt.Host = envHost
	}
	if hostFlag != "" {
		rt.Host = hostFlag
	}

	if envPort := strings.TrimSpace(os.Getenv(EnvPort)); envPort != "" {
		if port, err := strconv.Atoi(envPort); err == nil {
			rt.Port = port
		}
	}
	if portFlag != 0 {
		rt.Port = portFlag
	}

	if envTruthy(os.Getenv(EnvTrustProxy)) {
		rt.TrustProxy = true
	}
	if trustProxyFlag {
		rt.TrustProxy = true
	}

	if envToken := strings.TrimSpace(os.Getenv(EnvToken)); envToken != "" {
		rt.Token = envToken
		rt.TokenFromEnv = true
	}

	if envPassword := os.Getenv(EnvPassword); strings.TrimSpace(envPassword) != "" {
		rt.PasswordFromEnv = true
		rt.EnvPassword = envPassword
	}

	return rt
}

func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func executableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	return filepath.Dir(resolved), nil
}
