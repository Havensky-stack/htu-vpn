package core

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"tailscale.com/net/socks5"
)

func TestOnlyOneAutomaticLogin(t *testing.T) {
	for _, test := range []struct {
		credentials bool
		cause       error
		want        int
	}{
		{true, ErrSessionRejected, 2}, {false, ErrSessionRejected, 1}, {true, io.EOF, 1}, {true, errors.New("bad password"), 1},
	} {
		count := 0
		err := runSessions(test.credentials, func() error {
			count++
			if count > 2 {
				t.Fatal("login loop")
			}
			return test.cause
		})
		if !errors.Is(err, test.cause) || count != test.want {
			t.Fatalf("attempts %v error %v", count, err)
		}
	}
}

func TestSocksReleasedAfterSessionShutdown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	err = serveTunnel(l, &socks5.Server{}, func(ctx context.Context) error {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := c.Write([]byte{5, 1, 0}); err != nil {
			return err
		}
		var reply [2]byte
		if _, err := io.ReadFull(c, reply[:]); err != nil {
			return err
		}
		if reply != [2]byte{5, 0} {
			return errors.New("SOCKS5 greeting failed")
		}
		return ErrSessionRejected
	})
	if !errors.Is(err, ErrSessionRejected) {
		t.Fatal(err)
	}
	next, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port leaked: %v", err)
	}
	next.Close()
}

func TestShutdownClosesExistingSocksClients(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var c net.Conn
	err = serveTunnel(l, &socks5.Server{}, func(ctx context.Context) error {
		c, err = net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			return err
		}
		c.SetDeadline(time.Now().Add(time.Second))
		if _, err = c.Write([]byte{5, 1, 0}); err != nil {
			return err
		}
		if _, err = io.CopyN(io.Discard, c, 2); err != nil {
			return err
		}
		return ErrSessionRejected
	})
	if !errors.Is(err, ErrSessionRejected) {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err = c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("client survived old login: %v", err)
	}
}

func TestBindFailureClosesAllocationAndDoesNotRetryLogin(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	allocation, peer := net.Pipe()
	defer peer.Close()
	c := NewEasyConnectClient("fixture")
	c.queryConn = allocation
	c.clientIp = []byte{10, 0, 0, 1}
	if err = c.ServeSocks5(occupied.Addr().String(), false); err == nil || errors.Is(err, ErrSessionRejected) {
		t.Fatal("unexpected bind result", err)
	}
	peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err = peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatal("allocation leaked", err)
	}
}

func TestNewLoginDoesNotInheritOldRules(t *testing.T) {
	first, second := NewEasyConnectClient("fixture"), NewEasyConnectClient("fixture")
	first.rules.AppendSingleDomainRule("example.org", []int{443, 443}, false)
	first.rules.AppendSingleDnsRule("example.org", "192.0.2.1", false)
	if first.rules.GetIpv4RuleLen() != 0 || second.rules.IsDnsRuleAvailable() || second.rules.IsDomainRuleAvailable() {
		t.Fatal("mixed login state")
	}
}
