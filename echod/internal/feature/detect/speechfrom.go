package detect

import (
	"sync"
	"time"
)

// speechFrom is where the request after a word starts, by wake word id, for the turn it opens (wakeHeard,
// voice.SpeechFrom). Set by a backend that knows (Amazon's, pryon_android.go), taken once.
var speechFrom = struct {
	sync.Mutex
	at map[string]time.Time
}{at: map[string]time.Time{}}

func setSpeechFrom(id string, at time.Time) {
	speechFrom.Lock()
	speechFrom.at[id] = at
	speechFrom.Unlock()
}

func takeSpeechFrom(id string) (time.Time, bool) {
	speechFrom.Lock()
	defer speechFrom.Unlock()
	at, ok := speechFrom.at[id]
	delete(speechFrom.at, id)
	return at, ok && time.Since(at) < 3*time.Second
}
