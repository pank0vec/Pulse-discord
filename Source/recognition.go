package main

// Metadata-only search. No audio capture, downloads, cookies, account or API keys.
import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const lookupPending = "Проверка по каталогу…"

func externalClient() *http.Client {
	return &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func metadataGet(client *http.Client, endpoint string, limit int64) ([]byte, error) {
	return metadataGetContext(context.Background(), client, endpoint, limit)
}
func metadataGetContext(ctx context.Context, client *http.Client, endpoint string, limit int64) (payload []byte, err error) {
	u, _ := url.Parse(endpoint)
	if u != nil {
		defer func() { fault(u.Hostname(), "Ошибка сетевого запроса", err) }()
	}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "Pulse/5.15.1 (metadata search)")
	req.Header.Set("Accept", "application/json, text/html;q=0.9")
	r, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	trace(req.URL.Hostname(), r.Status)
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("metadata HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("metadata response too large")
	}
	return b, nil
}
func trackParts(t Track) (string, string) {
	title, artist := strip(t.Title), strip(t.Artist)
	for _, sep := range []string{" — ", " – ", " - "} {
		if a, b, ok := strings.Cut(title, sep); ok && a != "" && b != "" {
			if artist == "" || norm(artist) == norm(a) {
				return strings.TrimSpace(b), strings.TrimSpace(a)
			}
			// The supplied title may contain an artist while Artist is a video channel.
			if t.Kind == "video" {
				return strings.TrimSpace(b), strings.TrimSpace(a)
			}
		}
	}
	return title, artist
}
func exactExternal(t Track, title, artist string, duration float64) bool {
	n, a := trackParts(t)
	if norm(n) == "" || norm(a) == "" || norm(n) != norm(title) || norm(a) != norm(artist) {
		return false
	}
	if t.Duration > 0 && duration > 0 && math.Abs(t.Duration-duration) > math.Min(45, math.Max(12, duration*.14)) {
		return false
	}
	return true
}
func textNode(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := m["simpleText"].(string); ok {
		return s
	}
	var b strings.Builder
	if a, ok := m["runs"].([]any); ok {
		for _, r := range a {
			if m, ok := r.(map[string]any); ok {
				if x, ok := m["text"].(string); ok {
					b.WriteString(x)
				}
			}
		}
	}
	return b.String()
}
func youtubeDuration(s string) float64 {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	var n int
	for _, p := range parts {
		x, e := strconv.Atoi(p)
		if e != nil || x < 0 {
			return 0
		}
		n = n*60 + x
	}
	return float64(n)
}
func ytData(b []byte) (any, error) {
	s := string(b)
	for _, prefix := range []string{"var ytInitialData =", "window[\"ytInitialData\"] =", "window['ytInitialData'] =", "ytInitialData ="} {
		if i := strings.Index(s, prefix); i >= 0 {
			var v any
			if e := json.NewDecoder(strings.NewReader(strings.TrimSpace(s[i+len(prefix):]))).Decode(&v); e == nil {
				return v, nil
			}
		}
	}
	return nil, fmt.Errorf("YouTube search metadata unavailable")
}

var musicMarker = regexp.MustCompile("(?i)official (music )?(video|audio)|lyric(s| video)?|music video|officially released|официальн(ый|ое) (клип|видео|аудио)|текст песни")

func parseYouTube(b []byte, t Track) (result, error) {
	v, e := ytData(b)
	if e != nil {
		return result{}, e
	}
	var results []result
	var walk func(any, int)
	walk = func(v any, depth int) {
		if depth > 64 || len(results) > 20 {
			return
		}
		switch m := v.(type) {
		case map[string]any:
			if x, ok := m["videoRenderer"].(map[string]any); ok {
				id, _ := x["videoId"].(string)
				raw := textNode(x["title"])
				owner := textNode(x["ownerText"])
				if owner == "" {
					owner = textNode(x["shortBylineText"])
				}
				dur := youtubeDuration(textNode(x["lengthText"]))
				// Only clearly music-related results with exact artist/title; never ordinary matching video titles.
				if videoID.MatchString(id) && dur > 0 && !spokenVideo.MatchString(raw) && (musicMarker.MatchString(raw) || strings.HasSuffix(strings.ToLower(owner), " - topic")) {
					title, artist := trackParts(Track{Title: raw, Artist: strings.TrimSuffix(owner, " - Topic"), Kind: "video"})
					if id != t.MediaID || strings.HasSuffix(strings.ToLower(owner), " - topic") {
						r := result{Title: title, Duration: dur, Provider: "YouTube", ExternalID: id}
						r.Artist.Name = artist
						results = append(results, r)
					}
				}
				return
			}
			for _, x := range m {
				walk(x, depth+1)
			}
		case []any:
			for _, x := range m {
				walk(x, depth+1)
			}
		}
	}
	walk(v, 0)
	return selectRecording(t, results), nil
}
func youtubeLookup(client *http.Client, t Track) (result, error) {
	return youtubeLookupContext(context.Background(), client, t)
}
func youtubeLookupContext(ctx context.Context, client *http.Client, t Track) (result, error) {
	b, e := metadataGetContext(ctx, client, "https://www.youtube.com/results?search_query="+url.QueryEscape(query(t)+" music"), 4<<20)
	if e != nil {
		return result{}, e
	}
	hit, err := parseYouTube(b, t)
	fault("YouTube", "Не удалось разобрать выдачу", err)
	return hit, err
}
func lucene(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "\"", "\\\"")
}
func internetLookup(client *http.Client, t Track) (result, error) {
	return internetLookupContext(context.Background(), client, t)
}
func internetLookupContext(ctx context.Context, client *http.Client, t Track) (result, error) {
	title, artist := trackParts(t)
	if norm(title) == "" {
		return result{}, nil
	}
	q := "recording:\"" + lucene(title) + "\" AND artist:\"" + lucene(artist) + "\""
	if titleSearch(t) {
		artist = ""
		q = "recording:\"" + lucene(title) + "\""
	}
	b, e := metadataGetContext(ctx, client, "https://musicbrainz.org/ws/2/recording/?fmt=json&limit=10&query="+url.QueryEscape(q), 1<<20)
	if e == nil {
		var data struct {
			Recordings []struct {
				Title   string
				Length  int64
				Score   int
				ID      string
				Credits []struct {
					Name   string
					Artist struct{ Name string }
				} `json:"artist-credit"`
			}
		}
		if json.Unmarshal(b, &data) == nil {
			var rows []result
			for _, r := range data.Recordings {
				if r.Score < 95 || len(r.Credits) == 0 {
					continue
				}
				a := r.Credits[0].Name
				if a == "" {
					a = r.Credits[0].Artist.Name
				}
				if a != "" {
					hit := result{Title: r.Title, Duration: float64(r.Length) / 1000, Provider: "MusicBrainz"}
					hit.Artist.Name = a
					rows = append(rows, hit)
				}
			}
			if hit := selectRecording(t, rows); foundResult(hit) {
				return hit, nil
			}
		}
	}
	// Public internet music catalogue as a secondary free metadata source.
	b, e = metadataGetContext(ctx, client, "https://itunes.apple.com/search?entity=song&limit=12&term="+url.QueryEscape(artist+" "+title), 1<<20)
	if e != nil {
		return result{}, e
	}
	var data struct {
		Results []struct {
			TrackName, ArtistName, Kind string
			TrackTimeMillis             int64
		}
	}
	if e = json.Unmarshal(b, &data); e != nil {
		return result{}, e
	}
	var rows []result
	for _, r := range data.Results {
		if r.Kind == "song" {
			hit := result{Title: r.TrackName, Duration: float64(r.TrackTimeMillis) / 1000, Provider: "iTunes"}
			hit.Artist.Name = r.ArtistName
			rows = append(rows, hit)
		}
	}
	return selectRecording(t, rows), nil
}
func foundResult(r result) bool { return r.ID > 0 || r.Provider != "" }

type externalLookupFunc func(*http.Client, Track) (result, error)

func cascade(t Track, deezer, extended, beta bool, first func(Track, bool) entry, yt, web externalLookupFunc) entry {
	if deezer {
		e := first(t, beta)
		if foundResult(e.Song) || !extended {
			return e
		}
	}
	if !extended {
		return entry{Info: "Внешняя проверка выключена", Until: time.Now().Add(time.Minute)}
	}
	client := externalClient()
	hit, e1 := yt(client, t)
	if foundResult(hit) {
		return entry{hit, "Подтверждено на YouTube", time.Now().Add(2 * time.Hour)}
	}
	hit, e2 := web(client, t)
	if foundResult(hit) {
		return entry{hit, "Подтверждено в интернете · " + hit.Provider, time.Now().Add(2 * time.Hour)}
	}
	info := "Совпадение не найдено"
	if e1 != nil || e2 != nil {
		info = "Часть источников недоступна · совпадение не найдено"
	}
	return entry{Info: info, Until: time.Now().Add(5 * time.Minute)}
}
