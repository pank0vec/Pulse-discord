package main

import (
	"testing"
	"time"
)

func TestCardPriorityAcrossPlayers(t *testing.T) {
	isolateUpgrade(t)
	options.Mode = "windows"
	soundSeen = time.Now()
	sounds = []Session{{Player: "Other.exe"}}
	pc = Track{seen: time.Now(), Sessions: []Session{{Player: "Other", Current: true, Title: "Old", State: "Unknown"}, {Player: "New", Title: "Live", State: "Playing", Duration: 150, Position: 20}}}
	if c := candidates(); len(c) != 1 || c[0].Title != "Live" || c[0].Position != 20 {
		t.Fatal(c)
	}
	pc.Sessions[0].State = "Playing"
	if windowsCard().Title != "Old" {
		t.Fatal("current session lost")
	}
	pc.Sessions[0].State = "Paused"
	if windowsCard().Title != "Live" {
		t.Fatal("paused")
	}
}
func TestGenericPackagedPlayer(t *testing.T) {
	isolateUpgrade(t)
	options.Mode = "windows"
	soundSeen = time.Now()
	sounds = []Session{{Player: "NewPlayer.exe"}}
	pc = Track{seen: time.Now(), Sessions: []Session{{Player: "Vendor.NewPlayer_xyz!App", Title: "Song", State: "Unknown"}}}
	if windowsCard().Title != "Song" {
		t.Fatal("package")
	}
	sounds[0].Player = "Player.exe"
	if windowsCard().Title != "" {
		t.Fatal("partial match")
	}
	sounds[0].Player = "NewPlayer.exe"
	soundSeen = time.Now().Add(-5 * time.Second)
	if windowsCard().Title != "" {
		t.Fatal("stale sound")
	}
}
func TestLegacyLocalPreview(t *testing.T) {
	isolateUpgrade(t)
	options.Mode = "windows"
	options.NoWarnings = true
	soundSeen = time.Now()
	sounds = []Session{{Player: "vlc.exe", Title: "Song - VLC media player"}, {Player: "chat.exe", Title: "Private"}}
	if presence().Title != "" {
		t.Fatal("automatic caption leak")
	}
	if s := snapshot(); !s["localOnly"].(bool) || s["track"].(Track).Title != "Song" || s["transport"] != "" {
		t.Fatal(s["track"])
	}
	options.NoWarnings = false
	detected()
	if ask.ID == "" {
		t.Fatal("missing confirmation")
	}
	if answer(ask.ID, true, "Song", "Artist") != "" || presence().Title != "Song" {
		t.Fatal("manual confirmation")
	}
}
func TestLegacyAmbiguity(t *testing.T) {
	isolateUpgrade(t)
	options.Mode = "windows"
	soundSeen = time.Now()
	sounds = []Session{{Player: "vlc.exe", Title: "Track"}, {Player: "aimp.exe", Title: "Other"}}
	if legacyCard().Title != "" {
		t.Fatal("ambiguous")
	}
	sounds = sounds[:1]
	pc = Track{seen: time.Now(), Sessions: []Session{{Player: "VLC", State: "Paused"}}}
	if legacyCard().Title != "" {
		t.Fatal("paused")
	}
	pc = Track{}
	sounds[0].Title = "C:/Private/file.mp3"
	if legacyCard().Title != "" {
		t.Fatal("path")
	}
}
