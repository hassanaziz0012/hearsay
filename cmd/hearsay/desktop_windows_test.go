package main

import (
	"testing"
	"unsafe"
)

func TestWinInputSize(t *testing.T) {
	// Win32 sizeof(INPUT) is 40 bytes on 64-bit Windows and 28 bytes on 32-bit Windows.
	want := uintptr(28)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		want = 40
	}
	if got := unsafe.Sizeof(winInput{}); got != want {
		t.Fatalf("sizeof(winInput) = %d, want %d", got, want)
	}
}

func TestRegisterCancelEsc(t *testing.T) {
	if err := registerCancelEsc(func() {}); err != nil {
		t.Fatalf("registerCancelEsc failed: %v", err)
	}
	// Idempotent second call while already registered.
	if err := registerCancelEsc(func() {}); err != nil {
		t.Fatalf("second registerCancelEsc failed: %v", err)
	}
	unregisterCancelEsc()
	// Can re-register cleanly after unregistering.
	if err := registerCancelEsc(func() {}); err != nil {
		t.Fatalf("re-registerCancelEsc failed: %v", err)
	}
	unregisterCancelEsc()
}
