package main

import (
	"path/filepath"
	"testing"
)

func TestAppearance(t *testing.T) {
	old, path := options, settingsFile
	defer func() { options = old; settingsFile = path }()
	settingsFile = filepath.Join(t.TempDir(), "Preferences.json")
	for i := 0; i < 5; i++ {
		if changeTheme(i, "#0fa2bc") != "" {
			t.Fatal(i)
		}
	}
	options.Appearance = Appearance{}
	loadPrefs()
	if options.Appearance.Theme != 4 || options.Appearance.Colors[2] != "#0FA2BC" {
		t.Fatal(options.Appearance)
	}
	if changeTheme(5, "") == "" || changeTheme(0, "#abcdxx") == "" {
		t.Fatal("validation")
	}
	if changeTheme(2, "") != "" || options.Appearance.Colors[2] != "" || options.Appearance.Colors[1] == "" {
		t.Fatal("reset")
	}
}
