package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func helperResult(stage, msg string) {
	_ = os.WriteFile(filepath.Join(stage, "result.txt"), []byte(msg), 0600)
}
func applyUpdateHelper(args []string) {
	if len(args) != 3 {
		return
	}
	pid, e := strconv.ParseUint(args[0], 10, 32)
	if e != nil || pid == 0 {
		return
	}
	stage, e := filepath.Abs(args[1])
	if e != nil {
		return
	}
	install, e := filepath.Abs(args[2])
	if e != nil {
		return
	}
	exe, e := os.Executable()
	if e != nil {
		return
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return
	}
	profile := filepath.Join(local, "Pulse", "Profile")
	rel, e := filepath.Rel(profile, stage)
	if e != nil || strings.ContainsAny(rel, "/\\") || !strings.HasPrefix(rel, "update-") ||
		!strings.EqualFold(filepath.Dir(exe), stage) || !strings.EqualFold(filepath.Base(exe), "Pulse-update-helper.exe") {
		return
	}
	if h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); e == nil {
		defer windows.CloseHandle(h)
		event, e := windows.WaitForSingleObject(h, 60000)
		if e != nil || event != windows.WAIT_OBJECT_0 {
			helperResult(stage, "Старый процесс не завершился.")
			return
		}
	} else if e != windows.ERROR_INVALID_PARAMETER {
		helperResult(stage, "Не удалось проверить завершение Pulse.")
		return
	}
	if e = installStagedUpdate(stage, install); e != nil {
		helperResult(stage, "Ошибка установки; восстановление выполнено по возможности: "+e.Error())
		return
	}
	helperResult(stage, "Обновление успешно установлено. Можно запустить Pulse.")
}
