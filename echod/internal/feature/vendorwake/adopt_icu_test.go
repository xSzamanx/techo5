//go:build !dot

package vendorwake

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlanICUOnlyFromAndroid9(t *testing.T) {
	for _, tc := range []struct {
		sdk  string
		want int
	}{{"25", 0}, {"28", 1}, {"", 0}} {
		sys := t.TempDir()
		real, err := filepath.EvalSymlinks(sys)
		if err != nil {
			t.Fatal(err)
		}
		prop := "ro.build.display.id=PS75741\n"
		if tc.sdk != "" {
			prop += "ro.build.version.sdk=" + tc.sdk + "\n"
		}
		if err := os.WriteFile(filepath.Join(sys, "build.prop"), []byte(prop), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(sys, "usr", "icu"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"icudt60l.dat", "other.dat"} {
			if err := os.WriteFile(filepath.Join(sys, "usr", "icu", n), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := planICU(real, sys)
		if err != nil {
			t.Fatalf("sdk %q: %v", tc.sdk, err)
		}
		if len(got) != tc.want {
			t.Fatalf("sdk %q: planned %d files, want %d", tc.sdk, len(got), tc.want)
		}
		if tc.want == 1 && got[0].rel != "system/usr/icu/icudt60l.dat" {
			t.Fatalf("planned %q", got[0].rel)
		}
	}
}
