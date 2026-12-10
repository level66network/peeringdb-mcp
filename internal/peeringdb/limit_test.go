package peeringdb_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

func spend(t *testing.T, client *peeringdb.Client, from, to uint32) {
	t.Helper()
	for asn := from; asn <= to; asn++ {
		if _, err := client.Network(keyed("k"), asn); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLongWaitIsRefusedAtOnce(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	spend(t, client, 1, 38)
	timer.Advance(time.Minute - 6*time.Second)
	started := time.Now()
	if _, err := client.Network(keyed("k"), 39); !errors.Is(err, peeringdb.ErrRateLimited) {
		t.Errorf("err = %v", err)
	}
	if time.Since(started) > time.Second || fake.count() != 38 {
		t.Errorf("waited %s, requests = %d", time.Since(started), fake.count())
	}
}

func TestWaitBeyondTheDeadlineIsRefusedAtOnce(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	spend(t, client, 1, 38)
	timer.Advance(time.Minute - 3*time.Second)
	ctx, cancel := context.WithTimeout(keyed("k"), 2*time.Second)
	defer cancel()
	started := time.Now()
	if _, err := client.Network(ctx, 39); !errors.Is(err, peeringdb.ErrRateLimited) {
		t.Errorf("err = %v", err)
	}
	if time.Since(started) > time.Second || fake.count() != 38 {
		t.Errorf("waited %s, requests = %d", time.Since(started), fake.count())
	}
}

func TestCancellingEndsAShortWait(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	spend(t, client, 1, 38)
	timer.Advance(time.Minute - 3*time.Second)
	ctx, cancel := context.WithCancel(keyed("k"))
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, err := client.Network(ctx, 39); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	if fake.count() != 38 {
		t.Errorf("requests = %d", fake.count())
	}
}

func TestCachedAnswersNeedNoBudget(t *testing.T) {
	client, _, _ := setup(t, oneNetwork)
	spend(t, client, 1, 38)
	ctx, cancel := context.WithCancel(keyed("k"))
	cancel()
	if _, err := client.Network(ctx, 1); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestBudgetReturnsAfterAMinute(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	spend(t, client, 1, 38)
	timer.Advance(time.Minute)
	spend(t, client, 39, 76)
	if fake.count() != 76 {
		t.Errorf("requests = %d", fake.count())
	}
}

func TestWaitingRequestGoesOutWhenASlotFrees(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	spend(t, client, 1, 38)
	// The wait is computed from the fake clock: 20ms remain.
	timer.Advance(time.Minute - 20*time.Millisecond)
	done := make(chan error, 1)
	go func() {
		_, err := client.Network(keyed("k"), 39)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("did not wait: %v", err)
	case <-time.After(5 * time.Millisecond):
	}
	timer.Advance(20 * time.Millisecond)
	select {
	case err := <-done:
		if err != nil || fake.count() != 39 {
			t.Errorf("err = %v, requests = %d", err, fake.count())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting")
	}
}

// Made-up keys must not get a budget each without end: the server would send
// them all on to PeeringDB.
func TestNewKeysAreRefusedWhenTheLimiterIsFull(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	for i := range peeringdb.MaxTrackedKeys {
		if _, err := client.Network(keyed(fmt.Sprintf("key-%d", i)), 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.Network(keyed("one-too-many"), 2); !errors.Is(err, peeringdb.ErrRateLimited) {
		t.Errorf("err = %v", err)
	}
	if fake.count() != peeringdb.MaxTrackedKeys {
		t.Errorf("requests = %d", fake.count())
	}
	timer.Advance(time.Minute + time.Second)
	if _, err := client.Network(keyed("one-too-many"), 2); err != nil {
		t.Errorf("after the window: %v", err)
	}
}
