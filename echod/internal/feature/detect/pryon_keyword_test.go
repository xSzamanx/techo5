package detect

import "testing"

func TestPryonKeyword(t *testing.T) {
	for path, want := range map[string]string{
		"/system/local/models/keyword/en-US/ALEXA/pryon.manifest":    "ALEXA",
		"/system/local/models/keyword/en-US/COMPUTER/pryon.manifest": "COMPUTER",
		"pryon.manifest": "",
	} {
		if got := pryonKeyword(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	for _, c := range []struct {
		own, got string
		ok       bool
	}{{"ALEXA", "ALEXA", true}, {"ALEXA", "alexa", true}, {"ALEXA", "STOP", false}, {"ALEXA", "HEY_DISNEY", false}, {"", "STOP", true}} {
		if pryonOwnKeyword(c.own, c.got) != c.ok {
			t.Errorf("own %q got %q: want %v", c.own, c.got, c.ok)
		}
	}
}
