package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const historyLimit = 5000

var privateData = regexp.MustCompile("(?i)https?://[^\\s]+|[a-z]:[\\\\/][^\\r\\n]*|(?:authorization|token|password|secret|x-pulse-key|x-pulse-code|cookie|bearer)[\\s:=]+[^,;]+|[a-z0-9_+/=-]{32,}|[0-9]{17,20}")

func safeDetail(s string) string {
	s = privateData.ReplaceAllString(s, "[скрыто]")
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 900 {
		return string(r[:900]) + "…"
	}
	return string(r)
}
func diagnostic(level, source, summary, detail string) {
	journal.Lock()
	defer journal.Unlock()
	journal.Lines = append(journal.Lines, Event{time.Now().Format("15:04:05.000"), level, source, summary, safeDetail(detail)})
	if len(journal.Lines) > historyLimit {
		journal.Lines = journal.Lines[len(journal.Lines)-historyLimit:]
	}
	journal.Revision++
}
func fault(source, stage string, e error) {
	if e == nil || errors.Is(e, context.Canceled) {
		return
	}
	var u *url.Error
	if errors.As(e, &u) {
		e = u.Err
	}
	diagnostic("ERROR", source, stage, e.Error())
}
func trace(source, detail string) { diagnostic("TRACE", source, "", detail) }
func monitorErrors(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line == "#< CLIXML" {
			continue
		}
		if strings.HasPrefix(line, "<Objs") && !strings.Contains(line, "S=\"Error\"") {
			continue
		}
		diagnostic("ERROR", "PowerShell", "Ошибка чтения медиаданных Windows", line)
	}
	if e := sc.Err(); e != nil {
		fault("PowerShell", "Не удалось прочитать сообщение об ошибке", e)
		io.Copy(io.Discard, r)
	}
}
func traceMedia(source string, t Track) {
	trace(source, fmt.Sprintf("Плеер %s · тип %s · позиция %.1f / %.1f с · играет %t · завершено %t · обложка %t", clean(t.Player), clean(t.Kind), t.Position, t.Duration, t.Playing, t.Ended, t.Art != "" || t.LocalArt != ""))
}
func uiFailure(stage string, line int, kind string) bool {
	if stage != "error" && stage != "promise" {
		return false
	}
	if !regexp.MustCompile("^[A-Za-z]{1,32}$").MatchString(kind) {
		kind = "Error"
	}
	diagnostic("ERROR", "Интерфейс", "Ошибка интерфейса Pulse", fmt.Sprintf("%s · %s · строка %d", stage, kind, line))
	return true
}
