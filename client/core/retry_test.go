package core

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"
)

func TestReconnectSurvivesDropsAndResetsAfterStableStream(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	now := time.Now()
	var delays []time.Duration
	p := retryPolicy{
		now: func() time.Time { return now },
		wait: func(_ context.Context, d time.Duration) error {
			delays = append(delays, d)
			if len(delays) == 8 {
				cancel()
				return ctx.Err()
			}
			return nil
		},
	}
	err := p.run(ctx, "recv", func(ready func()) error {
		if len(delays) == 7 {
			ready()
			now = now.Add(time.Minute)
		}
		return io.EOF
	})
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 1}
	for i := range want {
		want[i] *= time.Second
	}
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(delays, want) {
		t.Fatalf("retry delays %v, error %v", delays, err)
	}
}

func TestOnlyConsecutiveGatewayRejectionsRequireLogin(t *testing.T) {
	reject := &handshakeError{code: 8}
	results := []error{reject, reject, io.EOF, reject, reject, reject}
	p := retryPolicy{now: time.Now, wait: func(context.Context, time.Duration) error { return nil }}
	err := p.run(context.Background(), "recv", func(ready func()) error {
		if len(results) == 0 {
			t.Fatal("ignored repeated handshake rejection")
		}
		e := results[0]
		results = results[1:]
		return e
	})
	if len(results) != 0 || !errors.Is(err, ErrSessionRejected) {
		t.Fatalf("remaining %d, error %v", len(results), err)
	}
}
