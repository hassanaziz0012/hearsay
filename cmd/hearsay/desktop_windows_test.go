package main

import "testing"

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
