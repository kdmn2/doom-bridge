package portlaunch

import (
	"strconv"
	"strings"

	"doom-bridge/internal/config"
	"doom-bridge/internal/runner"
)

// Apply writes the launch settings of cfg, and those of one port, into doc. Settings that are
// empty or zero are skipped, so whatever the document already has stays. port may be nil.
// owned are the separator titles of doom-bridge's presets (used where options are per preset).
func Apply(doc *runner.Doc, cfg config.Config, port *config.Port, owned []string) {
	l := cfg.Launch
	if l.Prefix != "" {
		doc.SetGlobal("cmd_prefix", l.Prefix)
	}
	if l.Args != "" {
		doc.SetGlobal("additional_args", l.Args)
	}
	if env := config.ParseEnv(l.Env); len(env) > 0 {
		doc.MergeGlobalEnv(env)
	}
	set := func(block, key string, val any) { doc.SetOption(block, key, val, owned) }
	if l.ResX > 0 {
		set("video_options", "resolution_x", l.ResX)
	}
	if l.ResY > 0 {
		set("video_options", "resolution_y", l.ResY)
	}
	if l.Monitor > 0 {
		set("video_options", "monitor_idx", l.Monitor)
	}
	for _, o := range []struct {
		on         bool
		block, key string
	}{
		{l.ShowFPS, "video_options", "show_fps"},
		{l.PistolStart, "gameplay_options", "pistol_start"},
		{l.FastMonsters, "gameplay_options", "fast_monsters"},
		{l.Respawn, "gameplay_options", "monsters_respawn"},
		{l.Cheats, "gameplay_options", "allow_cheats"},
		{l.NoMonsters, "gameplay_options", "no_monsters"},
		{l.NoMusic, "audio_options", "no_music"},
		{l.NoSFX, "audio_options", "no_sfx"},
		{l.NoSound, "audio_options", "no_sound"},
	} {
		if o.on {
			set(o.block, o.key, true)
		}
	}
	if port == nil {
		return
	}
	if n, err := strconv.Atoi(strings.TrimSpace(port.Compat)); err == nil && n >= 0 {
		set("compatibility_options", "compat_mode", n)
	}
	doc.AddPresetArgs(owned, port.Args, config.ParseEnv(port.Env))
	if runner.IsHelion(port.Name) {
		// Switches Helion lacks would be read as extra files (see runner.IsHelion), so none of them
		// may reach its command line, whatever DoomRunner has stored.
		set("video_options", "resolution_x", 0)
		set("video_options", "resolution_y", 0)
		set("video_options", "monitor_idx", 0)
		set("video_options", "show_fps", false)
		set("gameplay_options", "monsters_respawn", false)
		set("audio_options", "no_sound", false)
		set("audio_options", "no_sfx", false)
		set("compatibility_options", "compat_mode", -1)
	}
}
