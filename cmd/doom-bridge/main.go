// Command doom-bridge syncs chosen Doom WAD Manager collections onto this machine and
// registers them as DoomRunnerPlus presets, which couch-doom then lists.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"time"

	"doom-bridge/internal/config"
	"doom-bridge/internal/couchdoom"
	"doom-bridge/internal/ctl"
	"doom-bridge/internal/dwm"
	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/gui"
	"doom-bridge/internal/savesync"
	"doom-bridge/internal/state"
	"doom-bridge/internal/syncer"
	"doom-bridge/internal/ui"
)

func main() {
	cfgPath := flag.String("config", config.DefaultPath(), "path of the config file")
	noOpen := flag.Bool("no-open", false, "with the web command: do not open the browser")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: doom-bridge [flags] [web|sync|saves|play]\n\n  (no command)  open the window (use this in Game Mode)\n  web           serve the same screen as a local web page for a desktop browser\n  sync          headless: sync the collections chosen last time\n  saves         headless: sync saved games and port config with the server\n  saves pull <device>   copy another device's saves here\n  play          headless: sync saves, run couch-doom, sync saves again\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if flag.Arg(0) == "sync" {
		os.Exit(headless(cfg))
	}
	if flag.Arg(0) == "saves" {
		os.Exit(headlessSaves(cfg, flag.Arg(1), flag.Arg(2)))
	}
	if flag.Arg(0) == "play" && flag.NArg() == 1 {
		os.Exit(play(cfg))
	}
	if flag.NArg() == 0 {
		gui.Run(ctl.New(*cfgPath, cfg))
		return
	}
	if flag.Arg(0) != "web" || flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	srv := &ui.Server{Ctl: ctl.New(*cfgPath, cfg)}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatalf("listen on %s: %v", cfg.Listen, err)
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Println("Doom Bridge is running at", url, "(Ctrl+C to quit)")
	if !*noOpen {
		go func() { time.Sleep(300 * time.Millisecond); _ = exec.Command("xdg-open", url).Start() }()
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		hs.Shutdown(ctx)
	}()
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func headless(cfg *config.Config) int {
	st, err := state.Load(config.DataDir())
	if err != nil {
		fmt.Fprintln(os.Stderr, "state:", err)
		return 1
	}
	if len(st.Selected) == 0 {
		fmt.Fprintln(os.Stderr, "no collections chosen yet; start doom-bridge and pick some first")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	res, err := syncer.Sync(ctx, syncer.Deps{
		Cfg: cfg, Client: dwm.New(cfg.ServerURL, cfg.Token), State: st,
		Log: func(m string) { fmt.Println(m) },
		LocateCouchDoom: func() (string, string) {
			return couchdoom.Locate(fsutil.Home(), filepath.SplitList(os.Getenv("PATH")))
		},
	}, st.Selected)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Printf("Done: %d synced, %d skipped\n", res.Synced, res.Skipped)
	return 0
}

func headlessSaves(cfg *config.Config, sub, device string) int {
	if cfg.ServerURL == "" || cfg.SavesToken == "" {
		fmt.Fprintln(os.Stderr, "set server_url and saves_token in the config first")
		return 1
	}
	if sub != "" && (sub != "pull" || device == "") {
		fmt.Fprintln(os.Stderr, "usage: doom-bridge saves [pull <device>]")
		return 2
	}
	if p := ctl.RunningPort(*cfg); p != "" {
		fmt.Fprintf(os.Stderr, "%s is running; close it before syncing saves\n", p)
		return 1
	}
	st, err := state.Load(config.DataDir())
	if err != nil {
		fmt.Fprintln(os.Stderr, "state:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	deps := savesync.Deps{Cfg: cfg, API: dwm.NewSaves(cfg.ServerURL, cfg.SavesToken), State: st, Log: func(m string) { fmt.Println(m) }}
	var res *savesync.Result
	if sub == "pull" {
		res, err = savesync.Pull(ctx, deps, device)
	} else {
		res, err = savesync.Sync(ctx, deps)
	}
	if err == nil {
		err = st.Save()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	for _, w := range res.Warnings {
		fmt.Println("Warning:", w)
	}
	fmt.Printf("Saves: %d uploaded, %d downloaded, %d conflict(s), %d unchanged\n", res.Uploaded, res.Downloaded, res.Conflicts, res.Unchanged)
	return 0
}

// play runs couch-doom between two saves syncs. A failed sync (offline, say) never keeps the
// player from playing; the exit code then reports it.
func play(cfg *config.Config) int {
	exe, err := couchdoom.Program(cfg.CouchDoomPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "couch-doom:", err)
		return 1
	}
	syncSaves := func() int {
		if cfg.ServerURL == "" || cfg.SavesToken == "" {
			fmt.Println("Saves sync is not set up; skipped")
			return 0
		}
		return headlessSaves(cfg, "", "")
	}
	before := syncSaves()
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	runErr := cmd.Run()
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "couch-doom:", runErr)
	}
	after := syncSaves()
	if runErr != nil || before != 0 || after != 0 {
		return 1
	}
	return 0
}
