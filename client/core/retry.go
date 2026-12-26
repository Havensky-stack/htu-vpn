package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

var ErrSessionRejected = errors.New("网关连续拒绝隧道握手，当前会话可能已失效")

type handshakeError struct{ code byte }

func (e *handshakeError) Error() string { return fmt.Sprintf("握手被拒 (0x%02x)", e.code) }

type retryPolicy struct {
	now  func() time.Time
	wait func(context.Context, time.Duration) error
}

func waitForRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Only a series of actual handshake replies can cause reauthentication.
// Dial errors, EOFs and timeouts never consume a login attempt.
func (p retryPolicy) run(ctx context.Context, name string, stream func(ready func()) error) error {
	delay := time.Second
	rejected := 0
	for ctx.Err() == nil {
		var connected time.Time
		err := stream(func() {
			connected = p.now()
			log.Printf("%s 通道已连接", name)
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !connected.IsZero() && p.now().Sub(connected) >= 30*time.Second {
			delay = time.Second
		}
		var reply *handshakeError
		if errors.As(err, &reply) {
			rejected++
			if rejected >= 3 {
				return fmt.Errorf("%w (%s, 0x%02x)", ErrSessionRejected, name, reply.code)
			}
		} else {
			rejected = 0
		}
		log.Printf("%s 通道中断 (%v)，%v 后重连", name, err, delay)
		if err := p.wait(ctx, delay); err != nil {
			return err
		}
		delay *= 2
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
	}
	return ctx.Err()
}
