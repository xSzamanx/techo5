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

// A turn asks whether the start is known before it decides about wake word audio, and the start is still there for the
// history afterwards.
func TestKnowsSpeechFrom(t *testing.T) {
	if knowsSpeechFrom(2) {
		t.Fatal("nothing said yet")
	}
	SpeechFrom(2, time.Now().Add(-100*time.Millisecond))
	if !knowsSpeechFrom(2) || !knowsSpeechFrom(2) {
		t.Fatal("known start not seen, or taken by asking")
	}
	if got := afterTheWord(2, time.Second); got >= time.Second {
		t.Fatalf("start gone after asking: %v", got)
	}
	SpeechFrom(2, time.Now().Add(-mic.Held-time.Second))
	if knowsSpeechFrom(2) {
		t.Fatal("stale start counted")
	}
	takeSpeechFrom(2)
}
