package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtensionReply(t *testing.T) {
	oldOpts, oldPair, oldBrowser := options, pairCode, browserOn
	defer func() { options, pairCode, browserOn = oldOpts, oldPair, oldBrowser; forgetHeld() }()
	options.Mode = "browser"
	browserOn = true
	pairCode = strings.Repeat("a", 32)
	forgetHeld()
	tabs = map[string]Track{}
	pc = Track{}
	defer func() { tabs = map[string]Track{}; detected() }()
	post := func(body string) string {
		r := httptest.NewRequest("POST", "http://127.0.0.1:39764/pulse", strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Pulse", "1")
		r.Header.Set("X-Pulse-Key", pairCode)
		w := httptest.NewRecorder()
		handle(w, r)
		return w.Body.String()
	}
	post(`{"tab":"8-0","active":true,"title":"Test","kind":"video","player":"www.youtube.com"}`)
	var s struct {
		Question question
		Track    Track
	}
	json.Unmarshal([]byte(post(`{"action":"status"}`)), &s)
	if s.Question.ID == "" || s.Track.Title != "" {
		t.Fatal("question")
	}
	res := post(`{"action":"yes","decisionID":"` + s.Question.ID + `","title":"Edited","artist":"Group"}`)
	if !strings.Contains(res, `"title":"Edited"`) {
		t.Fatal(res)
	}
	post(`{"tab":"8-0","title":""}`)
	if current().Title != "" {
		t.Fatal("pause")
	}
}
