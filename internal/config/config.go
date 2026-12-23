package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultPort     = 8080
	DefaultFileName = "config.json"
)

// Config is persisted next to the executable (or at --config).
// Token is never logged.
type Config struct {
	Token string `json:"token"`
	Port  int    `json:"port"`
}

func Default() Config {
	return Config{Port: DefaultPort}
}

func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, got %d", c.Port)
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
	if err := cfg.Validate(); err != nil {
		return Default(), err
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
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
