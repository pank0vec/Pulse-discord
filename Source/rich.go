package main

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type service struct{ Name, Domain string }

func platform(t Track) service {
	p := strings.ToLower(t.Player)
	for _, s := range []service{{"YouTube Music", "music.youtube.com"}, {"YouTube", "youtube.com"}, {"Яндекс Музыка", "music.yandex.ru"}, {"Spotify", "spotify.com"}, {"SoundCloud", "soundcloud.com"}, {"Apple Music", "music.apple.com"}, {"Deezer", "deezer.com"}, {"VK Музыка", "music.vk.com"}, {"TIDAL", "tidal.com"}} {
		if p == s.Domain || strings.HasSuffix(p, "."+s.Domain) {
			return s
		}
		if s.Name == "Яндекс Музыка" && (p == "music.yandex.com" || p == "music.yandex.kz" || p == "music.yandex.by") {
			return s
		}
		if t.Source == "Windows" && strings.Contains(strings.ReplaceAll(p, ".", ""), strings.ToLower(strings.ReplaceAll(s.Name, " ", ""))) {
			return s
		}
	}
	if t.Source == "Windows" && strings.Contains(strings.ReplaceAll(p, ".", ""), "yandexmusic") {
		return service{"Яндекс Музыка", "music.yandex.ru"}
	}
	return service{}
}

var publicPath = regexp.MustCompile(`^(/[a-zA-Z0-9._~-]+)+/?$`)
var videoID = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)
var songID = regexp.MustCompile(`^[a-zA-Z0-9]{22}$`)
var soundCloudID = regexp.MustCompile("^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+$")
var yandexID = regexp.MustCompile(`^[0-9]{1,14}/[0-9]{1,14}$`)

func artwork(t Track) string {
	if t.Cover != "" && coverFormat.MatchString(t.Cover) {
		return t.Cover
	}
	if t.Provider == "YouTube" && videoID.MatchString(t.ExternalID) {
		return "https://i.ytimg.com/vi/" + t.ExternalID + "/hqdefault.jpg"
	}
	if t.Caption || t.Source != "Браузер" {
		return ""
	}
	u, e := url.Parse(t.Art)
	if e == nil && len(t.Art) <= 256 && u.Scheme == "https" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.RawPath == "" && publicPath.MatchString(u.Path) && !strings.Contains(u.Path, "..") {
		s := platform(t).Domain
		for _, domain := range map[string][]string{
			"spotify.com": {"i.scdn.co"}, "music.yandex.ru": {"avatars.yandex.net", "avatars.mds.yandex.net", "avatars.yandex.ru"}, "youtube.com": {"i.ytimg.com"}, "music.youtube.com": {"i.ytimg.com", "lh3.googleusercontent.com"}, "soundcloud.com": {"i1.sndcdn.com"}, "music.apple.com": {"is1-ssl.mzstatic.com", "is2-ssl.mzstatic.com"}, "deezer.com": {"cdn-images.dzcdn.net", "e-cdns-images.dzcdn.net"},
		}[s] {
			if u.Host == domain {
				return u.String()
			}
		}
	}
	if (t.Player == "www.youtube.com" || t.Player == "music.youtube.com") && videoID.MatchString(t.MediaID) {
		return "https://i.ytimg.com/vi/" + t.MediaID + "/hqdefault.jpg"
	}
	return ""
}
func destination(t Track) (string, string) {
	if t.Title == "" || t.Caption || strings.HasPrefix(t.Source, "Заголовок") {
		return "", ""
	}
	if t.Source == "Браузер" {
		switch t.Player {
		case "www.youtube.com", "music.youtube.com", "youtube.com":
			if videoID.MatchString(t.MediaID) {
				return "Послушать", "https://" + t.Player + "/watch?v=" + t.MediaID
			}
		case "soundcloud.com", "www.soundcloud.com":
			if soundCloudID.MatchString(t.MediaID) {
				return "Послушать", "https://soundcloud.com/" + t.MediaID
			}
		case "open.spotify.com":
			if songID.MatchString(t.MediaID) {
				return "Послушать", "https://open.spotify.com/track/" + t.MediaID
			}
		case "music.yandex.ru", "music.yandex.com", "music.yandex.kz", "music.yandex.by":
			if yandexID.MatchString(t.MediaID) {
				return "Послушать", "https://" + t.Player + "/album/" + strings.Replace(t.MediaID, "/", "/track/", 1)
			}
		}
	}
	if t.Provider == "YouTube" && videoID.MatchString(t.ExternalID) {
		return "Послушать", "https://www.youtube.com/watch?v=" + t.ExternalID
	}
	if t.CatalogID > 0 {
		return "Послушать", "https://www.deezer.com/track/" + strconv.FormatInt(t.CatalogID, 10)
	}
	if t.Artist == "" {
		return "", ""
	}
	q := strings.TrimSpace(t.Artist + " " + t.Title)
	for len(q) > 0 {
		link := "https://music.youtube.com/search?q=" + url.QueryEscape(q)
		if len(link) <= 256 {
			return "Найти трек", link
		}
		r := []rune(q)
		q = string(r[:len(r)-1])
	}
	return "", ""
}
func enrich(a map[string]any, t Track) {
	a["status_display_type"] = 2
	if label, link := destination(t); link != "" {
		a["buttons"] = []map[string]string{{"label": label, "url": link}}
	}
	if t.Caption || strings.HasPrefix(t.Source, "Заголовок") {
		return
	}
	s := platform(t)
	assets := map[string]string{}
	if art := artwork(t); art != "" {
		assets["large_image"] = art
		assets["large_text"] = t.Title
	}
	if s.Domain != "" {
		size := "small"
		if len(assets) == 0 {
			size = "large"
		}
		assets[size+"_image"] = "https://www.google.com/s2/favicons?domain=" + s.Domain + "&sz=128"
		assets[size+"_text"] = s.Name
	}
	if len(assets) > 0 {
		a["assets"] = assets
	}
}
func preview(t Track) map[string]any {
	if t.Card {
		return map[string]any{"cover": "", "service": "Карточка активности", "position": 0, "label": "", "url": ""}
	}
	label, link := destination(t)
	position := positionNow(t)
	cover := artwork(t)
	if strings.HasPrefix(t.LocalArt, "data:image/jpeg;base64,") || strings.HasPrefix(t.LocalArt, "data:image/png;base64,") {
		cover = t.LocalArt
	}
	return map[string]any{"cover": cover, "service": platform(t).Name, "position": position, "label": label, "url": link}
}
