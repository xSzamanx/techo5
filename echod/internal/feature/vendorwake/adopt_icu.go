package vendorwake

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// icuMinSDK is the first Android release (9, Fire OS 7) whose bionic the engine cannot start without
// its ICU data: on the Echo Show 8 2nd gen, pryon_stream dies with SIGSEGV at 0xfffffff8 right after
// "bionic-icu: couldn't open libicuuc.so" when <system>/usr/icu is missing, and runs with it
// (this fork, 2026-12-15). Fire OS 6 units run without it, so they are not given the 20-odd MB.
const icuMinSDK = 28

// planICU plans <system>/usr/icu/icudt*.dat into the mini root, where adoptICU is set and the unit's
// Fire OS is Android 9 or later. A unit without the file adopts as before.
func planICU(realSystem, systemDir string) ([]plannedFile, error) {
	if !adoptICU || buildSDK(realSystem, systemDir) < icuMinSDK {
		return nil, nil
	}
	dir, err := resolveWithin(realSystem, filepath.Join(systemDir, "usr", "icu"))
	if err != nil {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	var planned []plannedFile
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "icudt") || !strings.HasSuffix(name, ".dat") || !isSafeBaseName(name) {
			continue
		}
		src, err := resolveWithin(realSystem, filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("usr/icu/%s: %w", name, err)
		}
		st, err := os.Stat(src)
		if err != nil {
			return nil, fmt.Errorf("usr/icu/%s: %w", name, err)
		}
		if !st.Mode().IsRegular() {
			continue
		}
		planned = append(planned, plannedFile{src: src, rel: path.Join("system/usr/icu", name), mode: 0o644, size: st.Size()})
	}
	return planned, nil
}

// buildSDK is ro.build.version.sdk from <system>/build.prop, or 0.
func buildSDK(realSystem, systemDir string) int {
	propPath, err := resolveWithin(realSystem, filepath.Join(systemDir, "build.prop"))
	if err != nil {
		return 0
	}
	f, err := os.Open(propPath)
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok && strings.TrimSpace(k) == "ro.build.version.sdk" {
			n, _ := strconv.Atoi(strings.TrimSpace(v))
			return n
		}
	}
	return 0
}
