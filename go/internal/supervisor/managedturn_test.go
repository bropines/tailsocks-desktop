package supervisor

import (
	"context"
	"errors"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/managed"
)

// A change of a paired device takes the turn of the account before its
// operation. Both are free again, whatever happens.
func TestManagedTakesTheTurn(t *testing.T) {
	ok, taken, free := false, 0, 0
	i := &Instance{left: true, cfg: &Config{}}
	i.acc.ID = "a1"
	i.cfg.Turn = func(_ context.Context, id string) (func(), bool) {
		if id != "a1" || !i.op.TryLock() {
			t.Errorf("the turn of %q was taken, or only after the operation", id)
		} else {
			i.op.Unlock()
		}
		if !ok {
			return nil, false
		}
		taken++
		return func() { free++ }, true
	}
	isFree := func(when string) {
		t.Helper()
		if !i.op.TryLock() {
			t.Fatalf("%s: the operation has not ended", when)
		}
		i.op.Unlock()
		if taken != free {
			t.Errorf("%s: %d turns were taken, and %d given back", when, taken, free)
		}
	}
	if _, err := (managedHost{i}).Lock(t.Context()); !errors.Is(err, ErrState) {
		t.Errorf("without the turn: %v", err)
	}
	isFree("without the turn")
	ok = true
	if _, err := (managedHost{i}).Lock(t.Context()); !errors.Is(err, managed.ErrStopped) || taken != 1 {
		t.Errorf("an account that has been left: %v after %d turns", err, taken)
	}
	isFree("an account that has been left")

	// While another operation runs, it does not wait longer than its time.
	if t.Failed() {
		return // it would never be locked, and unlocking it would crash
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	i.cfg.Turn = func(context.Context, string) (func(), bool) {
		taken++
		i.op.Lock() // it begins between the two
		return func() { free++ }, true
	}
	if _, err := (managedHost{i}).Lock(ctx); !errors.Is(err, ErrState) {
		t.Errorf("during another operation: %v", err)
	}
	i.op.Unlock()
	isFree("during another operation")
}
