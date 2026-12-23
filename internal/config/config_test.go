package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != DefaultPort {
		t.Fatalf("port = %d, want %d", cfg.Port, DefaultPort)
	}
	if cfg.Host != DefaultHost {
		t.Fatalf("host = %q, want %q", cfg.Host, DefaultHost)
	}
	if cfg.TokenSet() {
		t.Fatal("expected empty token")
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Config{Token: "secret-token-value", Host: DefaultHost, Port: 9090}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestValidateRejectsBadPort(t *testing.T) {
	cfg := Config{Port: 70000}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for invalid port")
	}
}

func TestMaskedTokenHidesSecret(t *testing.T) {
	cfg := Config{Token: "abcdefghijklmnop"}
	masked := cfg.MaskedToken()
	if masked == cfg.Token {
		t.Fatal("token was not masked")
	}
	if masked[len(masked)-4:] != "mnop" {
		t.Fatalf("masked token %q should keep last 4 characters", masked)
	}
}

func TestLoadRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestApplyOverridesPrefersEnvToken(t *testing.T) {
	t.Setenv(EnvToken, "env-token-value")
	t.Setenv(EnvHost, "0.0.0.0")
	rt := ApplyOverrides(Config{Token: "disk-token", Host: DefaultHost, Port: DefaultPort}, "", 0, false)
	if !rt.TokenFromEnv || rt.Token != "env-token-value" {
		t.Fatalf("expected env token, got %+v", rt)
	}
	if rt.DiskToken != "disk-token" {
		t.Fatalf("disk token = %q", rt.DiskToken)
	}
	if rt.Host != "0.0.0.0" {
		t.Fatalf("host = %q", rt.Host)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	if !IsLoopbackHost("127.0.0.1") || !IsLoopbackHost("localhost") {
		t.Fatal("expected loopback hosts")
	}
	if IsLoopbackHost("0.0.0.0") || IsLoopbackHost("192.168.1.10") {
		t.Fatal("did not expect non-loopback hosts to count as loopback")
	}
}

func TestResolvePathUsesExplicitFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	got, err := ResolvePath(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
