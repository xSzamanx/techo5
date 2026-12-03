//go:build android && arm && cgo

package detect

import (
	"encoding/binary"
	"os"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// TestPryonStopIsNoWake: the firmware's en-US ALEXA set reports STOP as an accept for a moment after its word, so
// "Alexa, stop" came to the backend as two accepts and the second was taken for another wake. Only the word's own
// keyword wakes now, and with music playing each STOP stops it (pryon_stopafter.go). It needs an Echo's firmware and a recording of "Alexa, stop" said once or more, so it runs
// only where they are given:
//
//	TECHO5_PRYON_MANIFEST=/system/local/models/keyword/en-US/ALEXA/pryon.manifest
//	TECHO5_PRYON_STOP_WAV=<16 kHz mono 16-bit, "Alexa ... stop" with a pause between phrases>
//	TECHO5_PRYON_STOP_TIMES=<how many times it is said>
//
// On an Echo running Fire OS, or in a bionic sandbox holding the firmware's /system (under qemu-arm).
func TestPryonStopIsNoWake(t *testing.T) {
	manifest, wav := os.Getenv("TECHO5_PRYON_MANIFEST"), os.Getenv("TECHO5_PRYON_STOP_WAV")
	if manifest == "" || wav == "" {
		t.Skip("TECHO5_PRYON_MANIFEST and TECHO5_PRYON_STOP_WAV not given")
	}
	if _, err := os.Stat("/system/lib/libpryon.so"); err != nil {
		t.Skip("no /system/lib/libpryon.so")
	}
	times := 1
	if s := os.Getenv("TECHO5_PRYON_STOP_TIMES"); s != "" {
		times = int(s[0] - '0')
	}
	raw, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 44 || string(raw[:4]) != "RIFF" || binary.LittleEndian.Uint32(raw[24:]) != 16000 {
		t.Fatal("want a 16 kHz WAV")
	}
	pcm := raw[44:]
	samples := make([]int16, len(pcm)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(pcm[2*i:]))
	}
	AlignDir = t.TempDir() // no aligner: each accept is reported at once
	pryonPropsNow = func() pryonProps { return pryonProps{music: true} }
	stops := make(chan struct{}, 16)
	wasStop := pryonStop
	defer func() { pryonStop = wasStop }()
	pryonStop = func() { stops <- struct{}{} }

	be, err := newPryonBackend()
	if err != nil {
		t.Fatal(err)
	}
	b := be.(*pryonBackend)
	defer b.close()
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa", Path: manifest}); err != nil {
		t.Fatal(err)
	}
	const frame = 160
	wakes := 0
	start := time.Now()
	for at := 0; at+frame <= len(samples)+2*pryonRate; at += frame {
		if due := start.Add(time.Duration(at) * time.Second / pryonRate); time.Until(due) > 0 {
			time.Sleep(time.Until(due))
		}
		in := make([]int16, frame)
		if at+frame <= len(samples) {
			in = samples[at : at+frame]
		}
		if scores, _ := b.feed(in); scores["amazon_alexa"] == 1 {
			wakes++
		}
	}
	time.Sleep(100 * time.Millisecond)
	t.Logf("%d wakes and %d stops for %d \"Alexa, stop\"", wakes, len(stops), times)
	if len(stops) != times {
		t.Errorf("%d stops over music, want %d", len(stops), times)
	}
	if wakes != times {
		t.Errorf("%d wakes, want %d: STOP taken for the wake word?", wakes, times)
	}
}
