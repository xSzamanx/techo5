package voice

import (
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
)

// Where the request after a wake word starts, where the engine that heard the word knows it: Amazon's, through
// echo-dot-assist's aligner (feature/detect/pryon_android.go, lib/wakealign), which reports a word once it knows where
// the word ended. A wake word's turn otherwise reaches back a fixed mic.History before the word was heard; with this
// it reaches back exactly to that start, as far as the microphones' history goes (mic.Held).
var speechFrom = struct {
	sync.Mutex
	at map[int]time.Time
}{at: map[int]time.Time{}}

// SpeechFrom says where the request after the wake word in slot starts, for the turn it is about to open.
func SpeechFrom(slot int, at time.Time) {
	speechFrom.Lock()
	speechFrom.at[slot] = at
	speechFrom.Unlock()
}

// takeSpeechFrom is SpeechFrom's word for slot, taken once; a stale one is dropped.
func takeSpeechFrom(slot int) (time.Time, bool) {
	speechFrom.Lock()
	defer speechFrom.Unlock()
	at, ok := speechFrom.at[slot]
	delete(speechFrom.at, slot)
	return at, ok && time.Since(at) < mic.Held
}

// knowsSpeechFrom is whether slot's engine said where the request starts, without taking it. Such a turn sends no wake
// word audio to Home Assistant: that path takes everything before the detection to be the word, and these engines
// report a word after its request has begun.
func knowsSpeechFrom(slot int) bool {
	speechFrom.Lock()
	defer speechFrom.Unlock()
	at, ok := speechFrom.at[slot]
	return ok && time.Since(at) < mic.Held
}

// afterTheWord is a wake word turn's history: back to where its request starts when that is known, else history.
func afterTheWord(slot int, history time.Duration) time.Duration {
	at, ok := takeSpeechFrom(slot)
	if !ok {
		return history
	}
	return min(max(time.Since(at), 0), mic.Held)
}
