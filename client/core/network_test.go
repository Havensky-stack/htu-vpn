package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNetworkSwitchAndWake(t *testing.T) {
	now := time.Unix(200, 0)
	state := networkState{}
	if state.changed(now, "wifi") || state.changed(now.Add(5*time.Second), "wifi") {
		t.Fatal("spurious restart")
	}
	if !state.changed(now.Add(10*time.Second), "ethernet") {
		t.Fatal("switch missed")
	}
	if !state.changed(now.Add(time.Minute), "ethernet") {
		t.Fatal("wake missed")
	}
	if state.changed(now.Add(65*time.Second), "ethernet") {
		t.Fatal("wake repeated")
	}
}

func TestSwitchCancelsBothStreamsBeforeRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	events := make(chan struct{}, 1)
	events <- struct{}{}
	stopped := make(chan struct{}, 2)
	err := runPair(ctx, events, func(ctx context.Context, rx bool) error {
		<-ctx.Done()
		stopped <- struct{}{}
		return ctx.Err()
	})
	if !errors.Is(err, errNetworkChanged) || len(stopped) != 2 {
		t.Fatalf("err %v stopped %d", err, len(stopped))
	}
}
