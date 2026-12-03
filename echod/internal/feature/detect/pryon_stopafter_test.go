package detect

import (
	"testing"
	"time"
)

func TestPryonIsStopAfter(t *testing.T) {
	for _, c := range []struct {
		kw            string
		begin, ownEnd uint64
		want          bool
	}{
		{"STOP", 20000, 16000, true},   // a quarter second after the word
		{"stop", 15000, 16000, true},   // overlapping Amazon's end a little
		{"STOP", 48000, 16000, true},   // 2 s after
		{"STOP", 48001, 16000, false},  // later than that: not the word's
		{"STOP", 4000, 16000, false},   // well before the word ended
		{"STOP", 20000, 0, false},      // no word of its own yet
		{"ALEXA", 20000, 16000, false}, // not STOP
	} {
		if got := pryonIsStopAfter(c.kw, c.begin, c.ownEnd); got != c.want {
			t.Errorf("pryonIsStopAfter(%q, %d, %d) = %v, want %v", c.kw, c.begin, c.ownEnd, got, c.want)
		}
	}
}

func TestPryonStopNowOnlyOverSound(t *testing.T) {
	was := pryonStop
	defer func() { pryonStop = was }()
	called := make(chan struct{}, 2)
	pryonStop = func() { called <- struct{}{} }
	if pryonStopNow("amazon_alexa", false) {
		t.Fatal("handed on with nothing sounding")
	}
	if !pryonStopNow("amazon_alexa", true) {
		t.Fatal("not handed on over sound")
	}
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("pryonStop not called")
	}
	select {
	case <-called:
		t.Fatal("pryonStop called twice")
	case <-time.After(50 * time.Millisecond):
	}
}
