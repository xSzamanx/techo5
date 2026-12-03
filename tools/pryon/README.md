# pryon_stream

The helper TECHO5 Linux runs for Amazon's own wake words
(`echod/internal/feature/detect/pryon_helper_linux.go`). Amazon's engine, `libpryon.so`, is an Android (bionic)
library from the device's own firmware, which a daemon built without cgo cannot load. So each word runs its engine,
and echo-dot-assist's wake word aligner, in this small process, fed over a pipe. Nothing of Amazon's is in this
folder or in a release: the library and its model sets come from the device's firmware.

## On the device

The daemon looks for a folder holding the device's firmware `/system`, `TECHO5_PRYON_ROOT` (by default
`/data/amzn-test`). When it is there, the firmware's words appear in the wake word select as "Alexa (Amazon)" and
the rest. Each runs as `chroot <root> /pryon_stream -m <manifest> -c 3 [-a /wakealign/<word>-en-US.wa -s ...]`.

The folder needs:

- the firmware's `/system`, taken from the device's own Fire OS (its `system` partition, or an OTA image);
- `/proc`, `/sys` and `/dev` bound in. The engine checks the CPU through them and is killed at start without them;
- `pryon_stream` at its root, built as below;
- optionally `/wakealign/<word>-en-US.wa` and the `.was` it names, from echo-dot-assist's `wakealign/`, for the
  aligner. Without them a request starts 100 ms before Amazon's end, as on the Panel without an aligner.

## Build

With the Android NDK (r28c), from the repository's root:

```
W=echod/internal/lib/wakealign
armv7a-linux-androideabi21-clang -O2 -fPIE -pie -DWAKEALIGN -I$W -o pryon_stream tools/pryon/pryon_stream.c \
    $W/wakealign.c $W/statefile.c -ldl -lm
```

Without `-DWAKEALIGN` and the two aligner files, it builds without `-a`.

## On a PC

It runs the same way in a bionic sandbox: bubblewrap with the firmware's `/system` as the root and a static
`qemu-arm` inside. Use a PID namespace, since bionic's mutexes deadlock with PIDs above 65535. Feed it audio at
real time: the engine drops audio fed faster. The backend's tests take `TECHO5_PRYON_HELPER` to run it that way
(`pryon_helper_linux_test.go`).
