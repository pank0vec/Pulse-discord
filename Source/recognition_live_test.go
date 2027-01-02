package main

import (
	"os"
	"testing"
)

// Optional smoke check of live metadata endpoints. Not part of offline tests.
func TestLiveKeylessMetadata(t *testing.T) {
	if os.Getenv("PULSE_TEST_LOOKUP") != "1" {
		t.Skip("requires external internet access")
	}
	t0 := Track{Title: "Für Elise", Artist: "Ludwig van Beethoven"}
	client := externalClient()
	youtube, e := youtubeLookup(client, t0)
	t.Logf("YouTube metadata: matched=%v, error=%v", foundResult(youtube), e)
	web, e := internetLookup(client, Track{Title: "Bohemian Rhapsody", Artist: "Queen"})
	t.Logf("Internet metadata: provider=%s, matched=%v, error=%v", web.Provider, foundResult(web), e)
	if !foundResult(youtube) && !foundResult(web) {
		t.Log("No live match; the application keeps the raw track or prompts according to settings.")
	}
}
