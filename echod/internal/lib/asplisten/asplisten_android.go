//go:build android

package asplisten

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// The front end's binder service on Fire OS ("audiosignalprocessor", com.amazon.asp.IAudioSignalProcessor),
// transaction 3 = command(int cmd, byte[] in, byte[] out), reached through the firmware's own service tool as
// echo-dot-assist does it (afe_parcel.c), so no binder library is needed: SET_LISTENING_MODE is 146, its input one
// int32. An app may call it (checked on an Echo Show 5, Fire OS 8149, as the Panel's own uid and SELinux context,
// 2026-12-03). An Android tablet without Amazon's front end has no such service: then nothing is sent.
const (
	serviceTool = "/system/bin/service"
	aspService  = "audiosignalprocessor"
	setListen   = "146"
)

var (
	look   sync.Once
	absent bool
)

func init() { apply = setListening }

func setListening(on bool) error {
	look.Do(func() {
		out, err := run("check", aspService)
		absent = err != nil || !strings.Contains(out, ": found")
		if absent {
			slog.Info("no Amazon front end here (no " + aspService + " service): its listening mode is not used")
		}
	})
	if absent {
		return nil
	}
	v := "0"
	if on {
		v = "1"
	}
	out, err := run("call", aspService, "3", "i32", setListen, "i32", "4", "i32", v, "i32", "4")
	if err != nil {
		return err
	}
	// "Result: Parcel(00000000 00000000 ...)": no exception, status 0
	if !strings.Contains(out, "Parcel(00000000 00000000 ") {
		return fmt.Errorf("refused: %s", strings.TrimSpace(out))
	}
	return nil
}

func run(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, serviceTool, args...).CombinedOutput()
	return string(b), err
}
