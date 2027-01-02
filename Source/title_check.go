package main

// Independent metadata-only title check. The query contains the title, never
// audio, playback URLs, account information or an explicit artist field.
import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

const titleFilterPrefix = "Проверка названия · БЕТА: "
const songQuestionPrefix = "Подтверждение песни · БЕТА: "

var titleCache = map[string]entry{}
var titleInFlight bool
var lastTitleSearch time.Time
var titleCancel context.CancelFunc

func cancelTitleLookupLocked() {
	if titleCancel != nil {
		titleCancel()
		titleCancel = nil
	}
}

func titleParts(t Track) (string, string) {
	p := t
	if videoRisk(t) {
		p.Kind = "video"
	}
	return trackParts(p)
}
func titleKey(t Track) string {
	n, a := titleParts(t)
	return fmt.Sprintf("%s\n%s\n%g\n%s", norm(n), norm(a), t.Duration, norm(t.Title))
}

// A title is evidence, not proof: require an exact normalized title and a
// measured length. Different artists with equally plausible hits need review.
func selectTitleRecording(t Track, rows []result) result {
	n, a := titleParts(t)
	n, a = norm(n), norm(a)
	raw := norm(t.Title)
	var best, known result
	ambiguous := false
	if n == "" || t.Duration < 25 || t.Duration > 1200 {
		return result{}
	}
	for _, r := range rows {
		rn, ra := norm(r.Title), norm(r.Artist.Name)
		if !foundResult(r) || ra == "" || rn == "" || (rn != n && rn != raw) || r.Duration <= 0 ||
			math.Abs(t.Duration-r.Duration) > 3 {
			continue
		}
		if ra == a && (!foundResult(known) || math.Abs(t.Duration-r.Duration) < math.Abs(t.Duration-known.Duration)) {
			known = r
		}
		if foundResult(best) && norm(best.Artist.Name) != ra {
			ambiguous = true
		}
		if !foundResult(best) || math.Abs(t.Duration-r.Duration) < math.Abs(t.Duration-best.Duration) {
			best = r
		}
	}
	if foundResult(known) {
		return known
	}
	if ambiguous || len([]rune(n)) < 4 {
		return result{}
	}
	return best
}

func titleLookup(ctx context.Context, t Track) entry {
	fail := entry{Info: "Нет однозначного совпадения названия и длительности", Until: time.Now().Add(5 * time.Minute)}
	n, _ := titleParts(t)
	if norm(n) == "" || t.Duration < 25 || t.Duration > 1200 {
		return fail
	}
	// Search both catalogs before accepting, so a conflicting artist can be
	// detected. Use a single shared bounded timeout.
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := externalClient()
	var rows []result
	ok := false
	// Split titles such as Artist - Song, but also check the unmodified title
	// against returned rows (some real song titles contain a dash).
	if b, err := metadataGetContext(ctx, client, "https://itunes.apple.com/search?entity=song&media=music&limit=25&term="+url.QueryEscape(n), 1<<20); err == nil {
		var d struct {
			Results []struct {
				TrackName, ArtistName, Kind string
				TrackTimeMillis             int64
			}
		}
		if json.Unmarshal(b, &d) == nil {
			ok = true
			for _, s := range d.Results {
				if s.Kind == "song" {
					r := result{Title: s.TrackName, Duration: float64(s.TrackTimeMillis) / 1000, Provider: "iTunes"}
					r.Artist.Name = s.ArtistName
					rows = append(rows, r)
				}
			}
		}
	}
	q := "recording:\"" + lucene(n) + "\""
	if b, err := metadataGetContext(ctx, client, "https://musicbrainz.org/ws/2/recording/?fmt=json&limit=25&query="+url.QueryEscape(q), 1<<20); err == nil {
		var d struct {
			Recordings []struct {
				ID, Title string
				Length    int64
				Credits   []struct {
					Name   string
					Artist struct{ Name string }
				} `json:"artist-credit"`
			}
		}
		if json.Unmarshal(b, &d) == nil {
			ok = true
			for _, s := range d.Recordings {
				var names []string
				for _, c := range s.Credits {
					a := c.Name
					if a == "" {
						a = c.Artist.Name
					}
					if a != "" {
						names = append(names, a)
					}
				}
				r := result{Title: s.Title, Duration: float64(s.Length) / 1000, Provider: "MusicBrainz", ExternalID: s.ID}
				r.Artist.Name = strings.Join(names, " & ")
				rows = append(rows, r)
			}
		}
	}
	if !ok {
		fail.Info = "Каталоги недоступны"
		fail.Until = time.Now().Add(2 * time.Minute)
		return fail
	}
	if r := selectTitleRecording(t, rows); foundResult(r) {
		return entry{Song: r, Info: "Совпали название и длительность", Until: time.Now().Add(2 * time.Hour)}
	}
	return fail
}

func cachedTitle(t Track) (entry, bool) {
	e, ok := titleCache[titleKey(t)]
	return e, ok && time.Now().Before(e.Until)
}

func searchTitle(t Track) entry {
	if e, ok := cachedTitle(t); ok {
		return e
	}
	if t.Kind == "window" || t.Duration < 25 || t.Duration > 1200 || norm(t.Title) == "" {
		return entry{Info: "Недостаточно данных о названии или длительности"}
	}
	if paused || titleInFlight || time.Since(lastTitleSearch) < 2*time.Second {
		return entry{Info: lookupPending}
	}
	k := titleKey(t)
	ctx, cancel := context.WithCancel(context.Background())
	titleCancel = cancel
	titleInFlight = true
	lastTitleSearch = time.Now()
	go func() {
		defer cancel()
		e := titleLookup(ctx, t)
		mu.Lock()
		defer mu.Unlock()
		titleInFlight = false
		titleCancel = nil
		if ctx.Err() != nil || !options.TitleCheckBeta {
			return
		}
		now := time.Now()
		for key, old := range titleCache {
			if now.After(old.Until) {
				delete(titleCache, key)
			}
		}
		if len(titleCache) >= 256 {
			for key := range titleCache {
				delete(titleCache, key)
				break
			}
		}
		titleCache[k] = e
	}()
	return entry{Info: lookupPending}
}
