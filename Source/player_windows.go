package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

func openPlayer(service string) string {
	site := map[string]string{"yt": "https://music.youtube.com/", "youtube": "https://www.youtube.com/", "spotify": "https://open.spotify.com/", "yandex": "https://music.yandex.ru/", "soundcloud": "https://soundcloud.com/"}[service]
	local := os.Getenv("LOCALAPPDATA")
	if site == "" || local == "" {
		return "Выбери музыкальный сервис"
	}
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), local} {
		if !filepath.IsAbs(base) {
			continue
		}
		path := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, e := os.Stat(path); e != nil {
			continue
		}
		cmd := exec.Command(path, "--user-data-dir="+filepath.Join(local, "Pulse", "MusicBrowser"), "--no-first-run", "--new-window", site)
		if err := cmd.Start(); err != nil {
			fault("Браузер", "Не удалось открыть Edge", err)
			break
		}
		go cmd.Wait()
		return "Открыто в отдельном окне Edge. Для отслеживания выбери «Карточка Windows»."
	}
	return "Не удалось открыть Microsoft Edge"
}
