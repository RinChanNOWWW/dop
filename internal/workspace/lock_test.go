package workspace

import (
	"errors"
	"testing"
)

func TestServeLockExclusivity(t *testing.T) {
	ws, err := Resolve(t.TempDir())
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}

	lock1, err := ws.AcquireServeLock("127.0.0.1:8765")
	if err != nil {
		t.Fatalf("first AcquireServeLock failed: %v", err)
	}

	// Second acquire on the exact same workspace must fail with ErrServeAlreadyLocked.
	lock2, err := ws.AcquireServeLock("127.0.0.1:8766")
	if !errors.Is(err, ErrServeAlreadyLocked) {
		if lock2 != nil {
			_ = lock2.Release()
		}
		t.Fatalf("expected ErrServeAlreadyLocked, got err=%v", err)
	}

	if err := lock1.Release(); err != nil {
		t.Fatalf("Release failed: %v", err)
	}

	// After releasing, another serve can acquire cleanly.
	lock3, err := ws.AcquireServeLock("127.0.0.1:8766")
	if err != nil {
		t.Fatalf("re-acquire after release failed: %v", err)
	}
	defer func() { _ = lock3.Release() }()

	if lock3.Info().Addr != "127.0.0.1:8766" {
		t.Fatalf("unexpected lock addr: %s", lock3.Info().Addr)
	}
}
