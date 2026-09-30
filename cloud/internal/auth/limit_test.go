package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestVerifyWaitsForASlotThenGivesUp(t *testing.T) {
	defer SetConcurrency(0)
	SetConcurrency(1)
	hash, err := HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	release, err := acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// With the only slot taken, a verification waits, then reports busy.
	start := time.Now()
	if _, err := Verify(context.Background(), "s3cret", hash); !errors.Is(err, ErrBusy) {
		t.Fatalf("Verify = %v, want ErrBusy", err)
	}
	if waited := time.Since(start); waited < maxWait-100*time.Millisecond {
		t.Fatalf("gave up after %s, want about %s", waited, maxWait)
	}
	// A cancelled caller is not told the service is busy.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Verify(ctx, "s3cret", hash); !errors.Is(err, context.Canceled) {
		t.Fatalf("Verify with a cancelled context = %v", err)
	}
	release()
	if ok, err := Verify(context.Background(), "s3cret", hash); err != nil || !ok {
		t.Fatalf("Verify with a free slot = %v %v", ok, err)
	}
}

func TestAutoConcurrencyIsBounded(t *testing.T) {
	if n := autoConcurrency(); n < 1 || n > 32 {
		t.Fatalf("autoConcurrency = %d", n)
	}
}
