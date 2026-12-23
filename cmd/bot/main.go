package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/CJProdz/Grok-test-repo/internal/auth"
	"github.com/CJProdz/Grok-test-repo/internal/bot"
	"github.com/CJProdz/Grok-test-repo/internal/config"
	"github.com/CJProdz/Grok-test-repo/internal/dashboard"
)

func main() {
	configFlag := flag.String("config", "", "path to config.json (default: ./config.json or next to the executable)")
	hostFlag := flag.String("host", "", "dashboard bind address (overrides config and DASHBOARD_HOST; default 127.0.0.1)")
	portFlag := flag.Int("port", 0, "dashboard port (overrides config and DASHBOARD_PORT; default 8080)")
	trustProxy := flag.Bool("trust-proxy", false, "trust X-Forwarded-Proto and X-Forwarded-For from a reverse proxy")
	noBrowser := flag.Bool("no-browser", false, "do not open the dashboard in a browser")
	noAutostart := flag.Bool("no-autostart", false, "do not start the Discord bot automatically")
	flag.Parse()

	cfgPath, err := config.ResolvePath(*configFlag)
	if err != nil {
		log.Fatalf("resolve config path: %v", err)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	rt := config.ApplyOverrides(cfg, strings.TrimSpace(*hostFlag), *portFlag, *trustProxy)
	if err := rt.Validate(); err != nil {
		log.Fatalf("invalid config: %v", err)
	}
	if rt.PasswordFromEnv && len(strings.TrimSpace(rt.EnvPassword)) < auth.MinPasswordLength {
		log.Fatalf("%s must be at least %d characters", config.EnvPassword, auth.MinPasswordLength)
	}
	if !rt.LoopbackOnly() && !rt.PasswordFromEnv && strings.TrimSpace(rt.PasswordHash) == "" {
		log.Fatalf("dashboard password is required when binding to %s; set %s or configure a password while bound to localhost", rt.Host, config.EnvPassword)
	}

	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		persist := cfg
		persist.Token = rt.DiskToken
		if rt.TokenFromEnv {
			persist.Token = ""
		}
		if err := config.Save(cfgPath, persist); err != nil {
			log.Fatalf("create config: %v", err)
		}
		log.Printf("created config file at %s", cfgPath)
	}

	manager := bot.NewManager()
	server := dashboard.New(cfgPath, rt, manager)
	if rt.PasswordFromEnv && !server.PasswordConfigured() {
		log.Fatalf("could not configure dashboard password from %s", config.EnvPassword)
	}
	if err := server.Start(); err != nil {
		log.Fatalf("start dashboard: %v", err)
	}

	url := server.URL()
	log.Printf("dashboard listening on %s", rt.ListenAddr())
	if rt.ListenAddr() != strings.TrimPrefix(url, "http://") {
		log.Printf("open the dashboard at %s", url)
	}
	log.Printf("config file: %s", cfgPath)
	if rt.TokenFromEnv {
		log.Printf("bot token loaded from %s", config.EnvToken)
	}
	if rt.PasswordFromEnv {
		log.Printf("dashboard password loaded from %s", config.EnvPassword)
	}

	if rt.TokenSet() && !*noAutostart {
		if err := manager.Start(rt.Token); err != nil {
			log.Printf("bot did not start: %v", err)
			log.Printf("open the dashboard to start the bot")
		} else {
			log.Printf("connecting to Discord...")
		}
	} else if !rt.TokenSet() {
		log.Printf("no bot token set; open the dashboard to add one")
	}

	if !*noBrowser && rt.LoopbackOnly() {
		openBrowser(url)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	log.Printf("shutting down...")
	manager.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "open %s in your browser\n", url)
	}
}
