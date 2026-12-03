package detect

import (
	"path/filepath"
	"strings"
)

// pryonKeyword is the keyword a firmware model set reports for its own word: the folder it is in, as Fire OS lays
// them out (/system/local/models/keyword/<locale>/<WORD>/pryon.manifest). "" where the path says nothing.
func pryonKeyword(manifest string) string {
	dir := filepath.Base(filepath.Dir(manifest))
	if dir == "." || dir == "/" || dir == "" {
		return ""
	}
	return strings.ToUpper(dir)
}

// pryonOwnKeyword is whether a result's keyword is the decoder's own word. A set reports others too: en-US ALEXA
// spots STOP for a moment after its word, so "Alexa, stop" came as two accepts, the second taken for another wake. A
// decoder whose keyword is not known takes every one, as before.
func pryonOwnKeyword(own, got string) bool {
	return own == "" || strings.EqualFold(own, got)
}
