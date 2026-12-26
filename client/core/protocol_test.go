package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"strings"
	"testing"
	"time"
)

func TestReceiveDialErrorReturns(t *testing.T) {
	if _, err := TLSConn(context.Background(), "missing-port"); err == nil {
		t.Fatal("invalid endpoint accepted")
	}
}

func TestRejectedStreamIsNotTrafficAndDoesNotLogSession(t *testing.T) {
	var logs bytes.Buffer
	original := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(original)
	var token [48]byte
	copy(token[:], "secret-fixture")
	conn, peer := net.Pipe()
	defer peer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go func() {
		var packet [64]byte
		if _, err := io.ReadFull(peer, packet[:]); err != nil {
			return
		}
		if packet[0] != 6 || !bytes.Equal(packet[4:52], token[:]) {
			t.Error("invalid receive request")
		}
		reply := make([]byte, 36)
		reply[0] = 8
		copy(reply[1:], "secret-reply")
		peer.Write(reply)
	}()
	err := runStream(ctx, conn, &token, &[4]byte{}, &EasyConnectEndpoint{}, true, true, func() { t.Fatal("accepted rejection") })
	var rejected *handshakeError
	if !errors.As(err, &rejected) || rejected.code != 8 {
		t.Fatalf("rejection lost: %v", err)
	}
	if strings.Contains(logs.String(), "secret") || strings.Contains(logs.String(), "00000000") {
		t.Error("raw handshake in logs")
	}
}

func TestIdleStreamsCanBeCancelled(t *testing.T) {
	for _, rx := range []bool{true, false} {
		conn, peer := net.Pipe()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		go func(rx bool) {
			defer peer.Close()
			if _, err := io.CopyN(io.Discard, peer, 64); err != nil {
				return
			}
			reply := make([]byte, 36)
			reply[0] = 2
			if rx {
				reply[0] = 1
			}
			peer.Write(reply)
			<-ctx.Done()
		}(rx)
		err := runStream(ctx, conn, &[48]byte{}, &[4]byte{}, &EasyConnectEndpoint{}, rx, false, cancel)
		cancel()
		if err == nil || ctx.Err() != context.Canceled {
			t.Fatalf("cancel failed: %v", err)
		}
	}
}

func TestSenderWritesAfterReconnectAndDetectsPeerClose(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ep := &EasyConnectEndpoint{outbound: make(chan []byte, 1)}
	for i := byte(1); i <= 2; i++ {
		conn, peer := net.Pipe()
		done := make(chan error, 1)
		go func() {
			done <- runStream(ctx, conn, &[48]byte{}, &[4]byte{4, 3, 2, 1}, ep, false, false, func() {})
		}()
		peer.SetDeadline(time.Now().Add(time.Second))
		var req [64]byte
		if _, err := io.ReadFull(peer, req[:]); err != nil || req[0] != 5 || req[60] != 4 {
			t.Fatal("TX request", err)
		}
		reply := make([]byte, 36)
		reply[0] = 2
		if _, err := peer.Write(reply); err != nil {
			t.Fatal(err)
		}
		ep.outbound <- []byte{i}
		var got [1]byte
		if _, err := io.ReadFull(peer, got[:]); err != nil || got[0] != i {
			t.Fatal("TX packet", err)
		}
		peer.Close()
		if err := <-done; !errors.Is(err, io.EOF) {
			t.Fatal("missed remote close", err)
		}
	}
}
