package main

import (
	"strings"
	"time"
)

// Match packaged app IDs, paths and executable names on component boundaries.
func matchesProcess(id, exe string) bool {
	exe = strings.TrimSuffix(strings.ToLower(exe), ".exe")
	if len(exe) < 3 || exe == "app" || exe == "player" || exe == "music" || exe == "приложение" {
		return false
	}
	for _, part := range strings.FieldsFunc(strings.ToLower(id), func(r rune) bool { return strings.ContainsRune(".!_\\/ {}", r) }) {
		if part == exe {
			return true
		}
	}
	return false
}
func audible(s Session) bool {
	if time.Since(soundSeen) >= 3*time.Second || s.Player == "" {
		return false
	}
	for _, a := range sounds {
		if sameApp(s.Player, a.Player) || matchesProcess(s.Player, a.Player) {
			return true
		}
	}
	return false
}
func windowsCard() Track {
	// Confirmed playback takes precedence over transitional states.
	var best Track
	score := 0
	for _, s := range pc.Sessions {
		if s.Title == "" {
			continue
		}
		rank := 0
		switch s.State {
		case "Playing":
			rank = 4
		case "Unknown", "Changing", "Opened":
			if !audible(s) {
				continue
			}
			rank = 1
		default:
			continue
		}
		if s.Current {
			rank += 2
		} else if rank == 4 && audible(s) {
			rank++
		}
		if rank <= score {
			continue
		}
		score = rank
		best = Track{Title: s.Title, Artist: s.Artist, Source: "Windows", Player: s.Player, Kind: s.Kind, Position: s.Position, Duration: s.Duration, seen: pc.seen, Current: s.Current, Playing: true, LocalArt: s.Thumbnail}
		if pc.Player == s.Player && pc.Title == s.Title && pc.Artist == s.Artist && pc.LocalArt != "" {
			best.LocalArt = pc.LocalArt
		}
	}
	if pc.Title != "" && (score == 0 || score < 4 && pc.Playing) {
		return pc
	}
	return best
}

// Only offer a local suggestion from known audio/video players. Window
// captions stay subject to explicit confirmation, even with warnings off.
func legacyCard() Track {
	var result Track
	for _, a := range sounds {
		name := strings.TrimSuffix(strings.ToLower(a.Player), ".exe")
		switch name {
		case "vlc", "aimp", "aimp3", "foobar2000", "musicbee", "winamp", "mpv", "mpc-hc", "mpc-hc64", "mpc-be", "mpc-be64", "potplayer", "potplayermini", "potplayermini64", "wmplayer", "itunes", "dopamine", "audacious", "strawberry", "clementine", "qmp", "soundcloud", "spotify", "applemusic", "yandexmusic":
		default:
			continue
		}
		if time.Since(pc.seen) < 10*time.Second {
			for _, s := range pc.Sessions {
				if (sameApp(a.Player, s.Player) || matchesProcess(s.Player, a.Player)) && (s.State == "Paused" || s.State == "Stopped" || s.State == "Closed") {
					return Track{}
				}
			}
		}
		title := clean(a.Title)
		if strings.ContainsAny(title, "/\\") || strings.Contains(title, "://") {
			continue
		}
		for _, suffix := range []string{"VLC media player", "Медиапроигрыватель VLC", "Windows Media Player", "Media Player Classic", name} {
			if strings.EqualFold(title, suffix) {
				title = ""
				break
			}
			for _, sep := range []string{" - ", " — ", " | "} {
				tail := sep + suffix
				if len(title) > len(tail) && strings.EqualFold(title[len(title)-len(tail):], tail) {
					title = strings.TrimSpace(title[:len(title)-len(tail)])
				}
			}
		}
		if title == "" {
			continue
		}
		if result.Title != "" {
			return Track{}
		}
		result = Track{Source: "Микшер", Player: a.Player, Title: title, Kind: "window", seen: soundSeen}
	}
	return result
}
func windowsFallback() []Track {
	if t := mixerTrack(); t.Player != "" {
		return []Track{t}
	}
	return nil
}
