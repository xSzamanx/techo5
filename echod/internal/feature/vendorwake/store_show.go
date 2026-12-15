//go:build !dot

package vendorwake

// storeDir is where a Show keeps the adopted engine (this fork). A Show's store is the read-only
// root filesystem's partition, so the copy goes to userdata, beside the daemon's own files.
const storeDir = "/data/techo5-linux"

// adoptICU is whether the adopted engine gets the unit's ICU data, which a Show's Fire OS 7 engine
// needs to start (adopt_icu.go). The Dots adopt as upstream does.
const adoptICU = true
