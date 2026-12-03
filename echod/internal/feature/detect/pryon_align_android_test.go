//go:build android && arm && cgo

package detect

import (
	"encoding/binary"
	"os"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// TestPryonAlignedReplay: Amazon's engine and the wake word aligner as on an Echo running Fire OS, on a recording of
// Amazon's processed stream fed at the pace audio comes; each wake's aligned start is logged ("the word aligned"), to
// be held against the same recording through TECHO5 Linux's helper (tools/pryon/pryon_stream -a). Runs only where given:
//
//	TECHO5_PRYON_MANIFEST   the model set
//	TECHO5_PRYON_ALIGN_WAV  16 kHz mono 16-bit
//	TECHO5_PRYON_ALIGN_DIR  the aligner models (echo-dot-assist's wakealign/)
func TestPryonAlignedReplay(t *testing.T) {
	manifest, wav, dir := os.Getenv("TECHO5_PRYON_MANIFEST"), os.Getenv("TECHO5_PRYON_ALIGN_WAV"), os.Getenv("TECHO5_PRYON_ALIGN_DIR")
	if manifest == "" || wav == "" || dir == "" {
		t.Skip("TECHO5_PRYON_MANIFEST, TECHO5_PRYON_ALIGN_WAV and TECHO5_PRYON_ALIGN_DIR not given")
	}
	raw, err := os.ReadFile(wav)
	if err != nil || len(raw) < 44 {
		t.Fatal("no recording", err)
	}
	samples := make([]int16, (len(raw)-44)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(raw[44+2*i:]))
	}
	wasDir, wasNow := AlignDir, pryonPropsNow
	defer func() { AlignDir, pryonPropsNow = wasDir, wasNow }()
	AlignDir = dir
	pryonPropsNow = func() pryonProps { return pryonProps{music: true} }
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
	wakes, start := 0, time.Now()
	for at := 0; at+frame <= len(samples)+2*pryonRate; at += frame {
		if due := start.Add(time.Duration(at) * time.Second / pryonRate); time.Until(due) > 0 {
			time.Sleep(time.Until(due))
		}
		in := make([]int16, frame)
		if at+frame <= len(samples) {
			in = samples[at : at+frame]
		}
		if s, _ := b.feed(in); s["amazon_alexa"] == 1 {
			wakes++
		}
	}
	t.Logf("%d wakes", wakes)
}
