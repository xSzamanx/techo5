//go:build cgo

// The wake word aligner of echo-dot-assist (hassmic, MIT: LICENSE.echo-dot-assist; wakealign.c and
// wakealign.h as they are there, at e3253ba): where a wake word really ends, found by aligning its phones to the audio
// with a cut-down Montreal Forced Aligner model, in the 2 s around where Amazon's engine said it ended, and where the
// request after it starts (in a pause after the word, its middle). Its models are hassmic's (<word>-<locale>.wa and the
// <acoustic model>.was beside them, CC BY 4.0, from MFA's pretrained models); on an Echo Show with hassmic installed
// they are in /system/hassmic. Measured there on 4586 requests: Amazon's end alone is right 42 % of the time, this 74 %
// (echo-dot-assist docs/wake-word-end.md).
package wakealign

/*
#cgo CFLAGS: -O2 -std=gnu11
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include "wakealign.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

const (
	// Before and After are the window around Amazon's end, in 16 kHz samples: 1.5 s before it, 0.5 s after.
	Before = C.WAKEALIGN_BEFORE
	After  = C.WAKEALIGN_AFTER
	// AdaptMin is how many requests the speaker adaptation needs before it is used.
	AdaptMin = C.WAKEALIGN_ADAPT_MIN
)

// Model is one wake word's aligner in one spoken language. Safe to read from one alignment at a time.
type Model struct{ p *C.struct_wakealign }

// Load reads a .wa and the .was it names beside it.
func Load(path string) (*Model, error) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	p := C.wakealign_load(cp)
	if p == nil {
		return nil, errors.New("wakealign: cannot load " + path)
	}
	return &Model{p: p}, nil
}

// Close frees it.
func (m *Model) Close() {
	if m != nil && m.p != nil {
		C.wakealign_free(m.p)
		m.p = nil
	}
}

// Space is the feature space its speaker adaptation belongs to (one per acoustic model).
func (m *Model) Space() uint64 { return uint64(C.wakealign_space(m.p)) }

// End is the sample in pcm (16 kHz mono) where the request after the word starts, -1 when nothing aligned. use, when
// it has a transform, aligns through it; add, when not nil, takes this window's statistics.
func (m *Model) End(pcm []int16, use, add *Adapt) int {
	if len(pcm) == 0 {
		return -1
	}
	var u, a *C.struct_wakealign_adapt
	if use != nil {
		u = use.p
	}
	if add != nil {
		a = add.p
	}
	return int(C.wakealign_end_adapt(m.p, (*C.int16_t)(unsafe.Pointer(&pcm[0])), C.size_t(len(pcm)), u, a))
}

// Adapt is one household's speaker adaptation in one feature space (about 0.5 MB, in C memory).
type Adapt struct{ p *C.struct_wakealign_adapt }

// NewAdapt makes an empty one for space.
func NewAdapt(space uint64) *Adapt {
	p := (*C.struct_wakealign_adapt)(C.calloc(1, C.sizeof_struct_wakealign_adapt))
	p.space = C.uint64_t(space)
	return &Adapt{p: p}
}

// Free releases it.
func (a *Adapt) Free() {
	if a != nil && a.p != nil {
		C.free(unsafe.Pointer(a.p))
		a.p = nil
	}
}

// Have is whether it holds a transform to align through; Requests how many requests it learned from.
func (a *Adapt) Have() bool    { return a.p.have != 0 }
func (a *Adapt) Requests() int { return int(a.p.requests) }

// Estimate makes the transform from what it learned; true when it did.
func (a *Adapt) Estimate() bool { return C.wakealign_estimate(a.p) == 1 }

// Load reads what was saved for its space; an error for a missing file, another space or a damaged one.
func (a *Adapt) Load(path string) error {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	if C.wakealign_adapt_load(a.p, cp) != 0 {
		return errors.New("wakealign: no speaker adaptation in " + path)
	}
	return nil
}

// Save writes it (a temporary file, fsync, rename).
func (a *Adapt) Save(path string) error {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	if C.wakealign_adapt_save(a.p, cp) != 0 {
		return errors.New("wakealign: cannot save " + path)
	}
	return nil
}
