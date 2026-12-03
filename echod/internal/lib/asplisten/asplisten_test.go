package asplisten

import (
	"sync"
	"testing"
	"time"
)

// TestHold: cleared at start, on while any request holds it, off once the last lets go; a second release does
// nothing; a failed set is tried again at the next change.
func TestHold(t *testing.T) {
	var mu sync.Mutex
	var got []bool
	fail := false
	apply = func(on bool) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, on)
		if fail {
			fail = false
			return errTest
		}
		return nil
	}
	defer func() { apply = nil }()
	settle := func(want []bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			mu.Lock()
			ok := len(got) == len(want)
			for i := 0; ok && i < len(want); i++ {
				ok = got[i] == want[i]
			}
			g := append([]bool(nil), got...)
			mu.Unlock()
			if ok {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("set %v, want %v", g, want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	a := Hold()
	settle([]bool{false, true})
	b := Hold()
	a()
	a()
	time.Sleep(50 * time.Millisecond)
	settle([]bool{false, true}) // b still holds it
	b()
	settle([]bool{false, true, false})
	mu.Lock()
	fail = true
	mu.Unlock()
	c := Hold()
	settle([]bool{false, true, false, true}) // refused once
	c()
	d := Hold()
	settle([]bool{false, true, false, true, true}) // asked again, and taken
	d()
	settle([]bool{false, true, false, true, true, false})
}

type testErr string

func (e testErr) Error() string { return string(e) }

const errTest = testErr("refused")
