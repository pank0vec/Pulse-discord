package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func writeAtomicUpdate(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".pulse-update-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}
func installStagedUpdate(stage, install string) error {
	root, e := filepath.EvalSymlinks(install)
	if e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(stage, "pulse-update.json"))
	if e != nil {
		return e
	}
	var m updateManifest
	if json.Unmarshal(b, &m) != nil || !validUpdate(m) {
		return fmt.Errorf("недопустимый список обновления")
	}
	// Fully validate every file before changing the installation.
	for _, name := range runtimeFiles {
		payload, e := os.ReadFile(filepath.Join(stage, filepath.FromSlash(name)))
		if e != nil || !strings.EqualFold(digest(payload), m.Files[name]) {
			return fmt.Errorf("контрольная сумма %s", name)
		}
	}
	type backup struct {
		path   string
		data   []byte
		exists bool
	}
	var backups []backup
	// Replace the executable last. If anything fails, restore all previous files.
	order := append(append([]string{}, runtimeFiles[1:]...), runtimeFiles[0])
	rollback := func() {
		for i := len(backups) - 1; i >= 0; i-- {
			v := backups[i]
			if v.exists {
				_ = writeAtomicUpdate(v.path, v.data)
			} else {
				_ = os.Remove(v.path)
			}
		}
	}
	for _, name := range order {
		dst := filepath.Join(install, filepath.FromSlash(name))
		src := filepath.Join(stage, filepath.FromSlash(name))
		if e2 := os.MkdirAll(filepath.Dir(dst), 0700); e2 != nil {
			rollback()
			return e2
		}
		resolved, e2 := filepath.EvalSymlinks(filepath.Dir(dst))
		if e2 != nil {
			rollback()
			return e2
		}
		rel, e2 := filepath.Rel(root, resolved)
		if e2 != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			rollback()
			return fmt.Errorf("путь установки за пределами Pulse")
		}
		if info, e2 := os.Lstat(dst); e2 == nil && info.Mode()&os.ModeSymlink != 0 {
			rollback()
			return fmt.Errorf("символическая ссылка в папке Pulse")
		}

		old, e := os.ReadFile(dst)
		if e != nil && !os.IsNotExist(e) {
			rollback()
			return e
		}
		payload, e2 := os.ReadFile(src)
		if e2 != nil {
			rollback()
			return e2
		}
		if !strings.EqualFold(digest(payload), m.Files[name]) {
			rollback()
			return fmt.Errorf("изменён файл %s", name)
		}
		if e2 = writeAtomicUpdate(dst, payload); e2 != nil {
			rollback()
			return e2
		}
		backups = append(backups, backup{dst, old, e == nil})
	}
	return nil
}
