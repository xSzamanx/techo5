//go:build android && arm && cgo

package detect

import (
	"encoding/binary"
	"os"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// TestPryonDecoderRestart runs the firmware's own libpryon on a recording that says the wake word over and over, as
// a burst of "Alexa"s or a TV might: libpryon ends its decoder after about a dozen detections in a short time and
// refuses every push after; the backend must make it again and go on accepting. It needs an Echo's firmware
// (/system/lib/libpryon.so and a model set) and such a recording, so it runs only where they are given:
//
//	TECHO5_PRYON_MANIFEST=/system/local/models/keyword/en-US/ALEXA/pryon.manifest
//	TECHO5_PRYON_WAV=<16 kHz mono 16-bit, the wake word every 2 to 3 s for a minute or more>
//
// On an Echo running Fire OS, or in a bionic sandbox holding the firmware's /system (under qemu-arm).
func TestPryonDecoderRestart(t *testing.T) {
	manifest, wav := os.Getenv("TECHO5_PRYON_MANIFEST"), os.Getenv("TECHO5_PRYON_WAV")
	if manifest == "" || wav == "" {
		t.Skip("TECHO5_PRYON_MANIFEST and TECHO5_PRYON_WAV not given")
	}
	if _, err := os.Stat("/system/lib/libpryon.so"); err != nil {
		t.Skip("no /system/lib/libpryon.so")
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
	AlignDir = t.TempDir()                                    // no aligner: each accept is reported at once
	pryonPropsNow = func() pryonProps { return pryonProps{} } // no player here: nothing plays

	be, err := newPryonBackend()
	if err != nil {
		t.Fatal(err)
	}
	b := be.(*pryonBackend)
	defer b.close()
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa", Path: manifest}); err != nil {
		t.Fatal(err)
	}
	// at the pace audio comes on the Echo: the engine decodes on threads of its own, behind the pushes
	const frame = 160
	accepts, last := 0, -1.0
	start := time.Now()
	for at := 0; at+frame <= len(samples)+2*pryonRate; at += frame {
		if due := start.Add(time.Duration(at) * time.Second / pryonRate); time.Until(due) > 0 {
			time.Sleep(time.Until(due))
		}
		in := make([]int16, frame) // two seconds of silence after the recording, for its last results
		if at+frame <= len(samples) {
			in = samples[at : at+frame]
		}
		scores, _ := b.feed(in)
		if scores["amazon_alexa"] == 1 {
			accepts++
			last = float64(at) / pryonRate
		}
	}
	d := b.decs["amazon_alexa"]
	if d == nil {
		t.Fatal("the word was taken out")
	}
	t.Logf("%.0f s of audio: %d accepts, the last at %.1f s; the decoder ended itself %d times", float64(len(samples))/pryonRate, accepts, last, d.ended)
	if d.dead {
		t.Error("no decoder at the end")
	}
	if d.ended == 0 {
		t.Log("the engine never ended its decoder: the recording is too short or too sparse to show the restart")
	} else if last < float64(len(samples))/pryonRate-10 {
		t.Errorf("no accept in the last %.0f s after the decoder was made again", float64(len(samples))/pryonRate-last)
	}
}
