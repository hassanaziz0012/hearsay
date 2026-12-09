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
