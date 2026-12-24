package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	credits "github.com/taziksh/beeper-tui"
	"github.com/taziksh/beeper-tui/internal/api"
	"github.com/taziksh/beeper-tui/internal/config"
	"github.com/taziksh/beeper-tui/internal/ui"
	"github.com/taziksh/beeper-tui/internal/ws"
)

func desktop() (config.Config, error) {
	cfg := config.Config{BaseURL: "http://127.0.0.1:23373"}
	home, err := os.UserHomeDir()
	if err != nil {
		return cfg, err
	}
	probe := http.Client{Timeout: time.Second}
	ready := func() bool {
		r, err := probe.Get(cfg.BaseURL)
		if err != nil {
			return false
		}
		r.Body.Close()
		return true
	}
	if !ready() {
		app := filepath.Join(home, "AppImages", "beeper.appimage")
		if err := exec.Command("systemd-run", "--user", "--collect", "--unit=beep-local", app, "--appimage-extract-and-run").Run(); err != nil {
			return cfg, fmt.Errorf("open Beeper Desktop and enable the Desktop API: %w", err)
		}
		fmt.Println("Starting Beeper Desktop…")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for !ready() {
			select {
			case <-ctx.Done():
				return cfg, fmt.Errorf("enable the API in Beeper Desktop settings")
			case <-time.After(400 * time.Millisecond):
			}
		}
	}
	secret, err := exec.Command("secret-tool", "lookup", "application", "beeper-tui").Output()
	cfg.Token = strings.TrimSpace(string(secret))
	if err != nil || cfg.Token == "" {
		return cfg, fmt.Errorf("unlock the desktop keyring or run beep to set up Beeper access")
	}
	return cfg, nil
}

func run() error {
	var cfg config.Config
	var err error
	if config.Token() != "" {
		cfg, err = config.Load()
		os.Unsetenv("BEEPER_ACCESS_TOKEN")
	} else {
		cfg, err = desktop()
	}
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "rimerelay-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.Setenv("TMPDIR", dir); err != nil {
		return err
	}
	events := ws.New(cfg)
	defer events.Close()
	_, err = tea.NewProgram(ui.New(api.New(cfg), events)).Run()
	return err
}
func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--credits" || os.Args[1] == "--license") {
		fmt.Println("RimeRelay · Polar Night\nBased on beeper-tui by Tazik Shahjahan · https://github.com/taziksh/beeper-tui")
		fmt.Print("\n", credits.License)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "RimeRelay:", err)
		os.Exit(1)
	}
}
