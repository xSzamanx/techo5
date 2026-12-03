//go:build android && arm && cgo

package detect

import (
	"os"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// TestPryonClientProperties: the firmware's libpryon takes what plays (AudioPlayerState, audio_playback,
// AlarmState) on a decoder when it is made, again when it changes, and on the new decoder after a restart. It
// needs an Echo's firmware, so it runs only where one is given:
//
//	TECHO5_PRYON_MANIFEST=/system/local/models/keyword/en-US/ALEXA/pryon.manifest
//
// On an Echo running Fire OS, or in a bionic sandbox holding the firmware's /system (under qemu-arm). What the
// properties do to the engine's decisions is the model's own: see techo5-fireos's tools/pryon_stream.c -p.
func TestPryonClientProperties(t *testing.T) {
	manifest := os.Getenv("TECHO5_PRYON_MANIFEST")
	if manifest == "" {
		t.Skip("TECHO5_PRYON_MANIFEST not given")
	}
	if _, err := os.Stat("/system/lib/libpryon.so"); err != nil {
		t.Skip("no /system/lib/libpryon.so")
	}
	var now pryonProps
	was := pryonPropsNow
	pryonPropsNow = func() pryonProps { return now }
	defer func() { pryonPropsNow = was }()
	AlignDir = t.TempDir()

	be, err := newPryonBackend()
	if err != nil {
		t.Fatal(err)
	}
	b := be.(*pryonBackend)
	defer b.close()
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa", Path: manifest}); err != nil {
		t.Fatal(err)
	}
	d := b.decs["amazon_alexa"]
	if !d.propsSent || d.props != (pryonProps{}) {
		t.Fatalf("not told at load: sent %v, %+v", d.propsSent, d.props)
	}
	quarter := func() {
		frame := make([]int16, 160)
		for i := 0; i < pryonPropsEvery/160; i++ {
			b.feed(frame)
		}
	}
	for _, p := range []pryonProps{{music: true}, {speech: true}, {alarm: true}, {music: true, alarm: true}, {}} {
		now = p
		quarter()
		if !d.propsSent || d.props != p || b.props != p {
			t.Fatalf("%+v not taken: sent %v, decoder %+v, backend %+v", p, d.propsSent, d.props, b.props)
		}
	}
	now = pryonProps{music: true}
	quarter()
	b.restart("amazon_alexa", d, 0)
	if d.dead || !d.propsSent || d.props != now {
		t.Fatalf("not told after a restart: dead %v, sent %v, %+v", d.dead, d.propsSent, d.props)
	}
}
