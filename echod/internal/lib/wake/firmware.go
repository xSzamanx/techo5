package wake

import (
	"os"
	"path/filepath"
)

// Amazon's own wake words, where the device's firmware still has them: an Echo Show running Fire OS
// with TECHO5 Panel on top (the Echo Show 5, checkers) keeps Pryon model sets under
// /system/local/models/keyword/<locale>/<WORD>/pryon.manifest, and runs them on the firmware's own
// libpryon.so (feature/detect/pryon_android.go), on the audio Fire OS's own front end has already
// beamformed and echo cancelled. They are listed beside the downloaded models under ids of their own,
// are never cache (cache.go), and only a build that can run them lists them (firmwareEngine).

// FirmwareRoot is where Fire OS keeps its keyword model sets. A var, for tests.
var FirmwareRoot = "/system/local/models/keyword"

// FirmwareLocale is the locale whose model sets are offered: Fire OS carries each word in about twenty,
// and offering all of them would bury the picker.
var FirmwareLocale = "en-US"

// firmwareWords are the words offered, in the picker's order. "(Amazon)" tells them apart from the
// microWakeWord models of the same name.
var firmwareWords = []struct{ dir, id, phrase string }{
	{"ALEXA", "amazon_alexa", "Alexa (Amazon)"},
	{"ECHO", "amazon_echo", "Echo (Amazon)"},
	{"COMPUTER", "amazon_computer", "Computer (Amazon)"},
	{"AMAZON", "amazon_amazon", "Amazon (Amazon)"},
}

// Firmware lists the firmware's wake words this build can run, none where it cannot or they are absent.
func Firmware() []Model {
	if !firmwareEngine {
		return nil
	}
	var out []Model
	for _, w := range firmwareWords {
		manifest := filepath.Join(FirmwareRoot, FirmwareLocale, w.dir, "pryon.manifest")
		if fi, err := os.Stat(manifest); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		out = append(out, Model{
			ID:        w.id,
			Phrase:    w.phrase,
			Languages: []string{FirmwareLocale[:2]},
			Kind:      KindPryon,
			Path:      manifest,
			Firmware:  true,
		})
	}
	return out
}
