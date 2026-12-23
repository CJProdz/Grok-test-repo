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
	"syscall"
	"time"

	"github.com/CJProdz/Grok-test-repo/internal/bot"
	"github.com/CJProdz/Grok-test-repo/internal/config"
	"github.com/CJProdz/Grok-test-repo/internal/dashboard"
)

func main() {
	configFlag := flag.String("config", "", "path to config.json (default: ./config.json or next to the executable)")
	portFlag := flag.Int("port", 0, "dashboard port (overrides config; default 8080)")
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
	if *portFlag != 0 {
		cfg.Port = *portFlag
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("invalid config: %v", err)
	}
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if err := config.Save(cfgPath, cfg); err != nil {
			log.Fatalf("create config: %v", err)
		}
		log.Printf("created config file at %s", cfgPath)
	}

	manager := bot.NewManager()
	server := dashboard.New(cfgPath, cfg, manager)
	if err := server.Start(); err != nil {
		log.Fatalf("start dashboard: %v", err)
	}

	url := server.URL()
	log.Printf("dashboard listening on %s", url)
	log.Printf("config file: %s", cfgPath)

	if cfg.TokenSet() && !*noAutostart {
		if err := manager.Start(cfg.Token); err != nil {
			log.Printf("bot did not start: %v", err)
			log.Printf("open the dashboard to set a token and start the bot")
		} else {
			log.Printf("connecting to Discord...")
		}
	} else if !cfg.TokenSet() {
		log.Printf("no bot token set; open the dashboard to add one")
	}

	if !*noBrowser {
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
