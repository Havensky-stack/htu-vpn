package gateway

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestFallbackIsLimitedToHTUGateway(t *testing.T) {
	for _, addr := range []string{"vpn.htu.edu.cn:443", "vpn.htu.edu.cn:444", "example.org:443"} {
		var addresses []string
		offline := func(_ context.Context, network, target string) (net.Conn, error) {
			addresses = append(addresses, target)
			return nil, errors.New("offline")
		}
		_, err := dial(context.Background(), "tcp", addr, offline)
		if err == nil || addresses[0] != addr {
			t.Fatal("must first try original endpoint")
		}
		if addr == "vpn.htu.edu.cn:443" {
			if len(addresses) != 2 || addresses[1] != "210.42.249.138:443" {
				t.Fatal(addresses)
			}
		} else if len(addresses) != 1 {
			t.Fatal(addresses)
		}
	}
}

func TestCancellationDoesNotRedial(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	_, err := dial(ctx, "tcp", "vpn.htu.edu.cn:443", func(context.Context, string, string) (net.Conn, error) {
		calls++
		cancel()
		return nil, ctx.Err()
	})
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("attempts %d error %v", calls, err)
	}
}
