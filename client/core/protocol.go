package core

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log"
	"net"
	"time"

	tls "github.com/refraction-networking/utls"

	"EasierConnect/core/gateway"
)

type FakeHeartBeatExtension struct {
	*tls.GenericExtension
}

func (e *FakeHeartBeatExtension) Len() int {
	return 5
}

func (e *FakeHeartBeatExtension) Read(b []byte) (n int, err error) {
	if len(b) < e.Len() {
		return 0, io.ErrShortBuffer
	}
	b[1] = 0x0f
	b[3] = 1
	b[4] = 1

	return e.Len(), io.EOF
}

const handshakeTimeout = 15 * time.Second

func TLSConn(ctx context.Context, server string) (*tls.UConn, error) {
	// dial vpn server
	dialConn, err := gateway.DialContext(ctx, "tcp", server)
	if err != nil {
		return nil, err
	}

	// using uTLS to construct a weird TLS Client Hello (required by Sangfor)
	// The VPN and HTTP Server share port 443, Sangfor uses a special SessionId to distinguish them. (which is very stupid...)
	conn := tls.UClient(dialConn, &tls.Config{InsecureSkipVerify: true}, tls.HelloCustom)

	random := make([]byte, 32)
	rand.Read(random) // Ignore the err
	conn.SetClientRandom(random)
	conn.SetTLSVers(tls.VersionTLS11, tls.VersionTLS11, []tls.TLSExtension{})
	conn.HandshakeState.Hello.Vers = tls.VersionTLS11
	conn.HandshakeState.Hello.CipherSuites = []uint16{tls.TLS_RSA_WITH_RC4_128_SHA, tls.FAKE_TLS_EMPTY_RENEGOTIATION_INFO_SCSV}
	conn.HandshakeState.Hello.CompressionMethods = []uint8{1, 0}
	conn.HandshakeState.Hello.SessionId = []byte{'L', '3', 'I', 'P', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	conn.Extensions = []tls.TLSExtension{
		&FakeHeartBeatExtension{},
	}

	return conn, nil
}

func handshake(conn net.Conn, opcode byte, token *[48]byte, suffix [4]byte) ([]byte, error) {
	if err := conn.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return nil, err
	}
	var request [64]byte
	request[0] = opcode
	copy(request[4:52], token[:])
	copy(request[60:], suffix[:])
	if _, err := conn.Write(request[:]); err != nil {
		return nil, err
	}
	var reply [1500]byte
	n, err := conn.Read(reply[:])
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return reply[:n], conn.SetDeadline(time.Time{})
}

func QueryIp(server string, token *[48]byte) ([]byte, *tls.UConn, error) {
	conn, err := TLSConn(context.Background(), server)
	if err != nil {
		return nil, nil, err
	}
	reply, err := handshake(conn, 0, token, [4]byte{255, 255, 255, 255})
	if err == nil && (len(reply) < 8 || reply[0] != 0) {
		err = errors.New("网关未分配有效的 VPN 地址")
	}
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	// Keep the allocation socket open throughout this session.
	return reply[4:8], conn, nil
}

func runStream(ctx context.Context, conn net.Conn, token *[48]byte, ipRev *[4]byte, ep *EasyConnectEndpoint, rx, debug bool, ready func()) error {
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-done:
		}
	}()
	opcode, expected := byte(5), byte(2)
	if rx {
		opcode, expected = 6, 1
	}
	reply, err := handshake(conn, opcode, token, *ipRev)
	if err != nil {
		return err
	}
	if reply[0] != expected {
		return &handshakeError{code: reply[0]}
	}
	ready()
	if rx {
		var packet [1500]byte
		for {
			n, err := conn.Read(packet[:])
			if err != nil {
				return err
			}
			ep.WriteTo(packet[:n])
			if debug {
				log.Printf("recv: %d bytes", n)
			}
		}
	}
	// An idle sender must also detect a remote close before the next write.
	disconnected := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, conn)
		if err == nil {
			err = io.EOF
		}
		disconnected <- err
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-disconnected:
			return err
		case packet := <-ep.outbound:
			if err := conn.SetWriteDeadline(time.Now().Add(handshakeTimeout)); err != nil {
				return err
			}
			n, err := conn.Write(packet)
			if err != nil {
				return err
			}
			if debug {
				log.Printf("send: %d bytes", n)
			}
		}
	}
}

func runProtocol(ctx context.Context, endpoint *EasyConnectEndpoint, server string, token *[48]byte, ipRev *[4]byte, debug bool) error {
	events := make(chan struct{}, 1)
	go watchNetwork(ctx, events)
	policy := retryPolicy{now: time.Now, wait: waitForRetry}
	for {
		err := runPair(ctx, events, func(ctx context.Context, rx bool) error {
			name := "发送"
			if rx {
				name = "接收"
			}
			return policy.run(ctx, name, func(ready func()) error {
				conn, err := TLSConn(ctx, server)
				if err != nil {
					return err
				}
				return runStream(ctx, conn, token, ipRev, endpoint, rx, debug, ready)
			})
		})
		if !errors.Is(err, errNetworkChanged) {
			return err
		}
		log.Printf("%v，正在重建收发通道", err)
	}
}
