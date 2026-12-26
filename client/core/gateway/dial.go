// Package gateway shares the same endpoint selection across login, resource
// requests and tunnel sockets. It never alters the HTTP host or TLS name.
package gateway

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"
)

const Address = "vpn.htu.edu.cn:443"
const fallback = "210.42.249.138:443" // Also excluded from TUN in flclash/HTU-FlClash.js.

func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: 12 * time.Second}
	return dial(ctx, network, address, d.DialContext)
}

func dial(ctx context.Context, network, address string, connect func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if address != Address {
		return connect(ctx, network, address)
	}
	first, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := connect(first, network, address)
	if err == nil || ctx.Err() != nil {
		return conn, err
	}
	log.Print("校园 VPN 网关域名连接失败，尝试备用 IPv4 地址")
	return connect(ctx, network, fallback)
}

func HTTPClient() *http.Client {
	return &http.Client{
		Timeout:       20 * time.Second,
		Transport:     &http.Transport{DialContext: DialContext, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
