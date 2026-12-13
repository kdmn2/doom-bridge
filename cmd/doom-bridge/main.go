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
	"doom-bridge/internal/state"
	"doom-bridge/internal/syncer"
	"doom-bridge/internal/ui"
)

func main() {
	cfgPath := flag.String("config", config.DefaultPath(), "path of the config file")
	noOpen := flag.Bool("no-open", false, "with the web command: do not open the browser")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: doom-bridge [flags] [web|sync]\n\n  (no command)  open the window (use this in Game Mode)\n  web           serve the same screen as a local web page for a desktop browser\n  sync          headless: sync the collections chosen last time\n\n")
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
