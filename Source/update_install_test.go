package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateInstallAndTamper(t *testing.T) {
	stage, install := t.TempDir(), t.TempDir()
	m := updateManifest{Version: "5.15.2", Files: map[string]string{}}
	for _, name := range runtimeFiles {
		payload := []byte("upgrade:" + name)
		for _, dir := range []string{stage, install} {
			if e := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0700); e != nil {
				t.Fatal(e)
			}
		}
		if e := os.WriteFile(filepath.Join(stage, name), payload, 0600); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(install, name), []byte("original"), 0600); e != nil {
			t.Fatal(e)
		}
		m.Files[name] = digest(payload)
	}
	b, _ := json.Marshal(m)
	os.WriteFile(filepath.Join(stage, "pulse-update.json"), b, 0600)
	target := filepath.Join(stage, "Extension/worker.js")
	os.WriteFile(target, []byte("tampered"), 0600)
	if installStagedUpdate(stage, install) == nil {
		t.Fatal("tampered update accepted")
	}
	if b, _ := os.ReadFile(filepath.Join(install, "Pulse.exe")); string(b) != "original" {
		t.Fatal("original executable modified")
	}
	os.WriteFile(target, []byte("upgrade:Extension/worker.js"), 0600)
	if e := installStagedUpdate(stage, install); e != nil {
		t.Fatal(e)
	}
	for _, name := range runtimeFiles {
		b, e := os.ReadFile(filepath.Join(install, name))
		if e != nil || digest(b) != m.Files[name] {
			t.Fatal(name, e)
		}
	}
}
