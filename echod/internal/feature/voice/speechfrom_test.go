package voice

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
)

func TestAfterTheWord(t *testing.T) {
	near := func(got, want time.Duration) bool {
		return got >= want-20*time.Millisecond && got <= want+80*time.Millisecond
	}
	// Known: the turn reaches back exactly there, later or earlier than the usual reach.
	SpeechFrom(0, time.Now().Add(-100*time.Millisecond))
	if got := afterTheWord(0, 400*time.Millisecond); !near(got, 100*time.Millisecond) {
		t.Fatalf("later start: %v", got)
	}
	SpeechFrom(0, time.Now().Add(-600*time.Millisecond))
	if got := afterTheWord(0, 250*time.Millisecond); !near(got, 600*time.Millisecond) {
		t.Fatalf("earlier start: %v", got)
	}
	// Taken once.
	if got := afterTheWord(0, 250*time.Millisecond); got != 250*time.Millisecond {
		t.Fatalf("second take: %v", got)
	}
	// Never further back than the microphones keep; stale is ignored.
	SpeechFrom(1, time.Now().Add(-mic.Held-time.Second))
	if got := afterTheWord(1, 250*time.Millisecond); got != 250*time.Millisecond {
		t.Fatalf("stale start used: %v", got)
	}
	// Not known: unchanged.
	if got := afterTheWord(1, 250*time.Millisecond); got != 250*time.Millisecond {
		t.Fatalf("unknown: %v", got)
	}
}
