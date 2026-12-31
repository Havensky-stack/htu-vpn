package core

import (
	"bytes"
	"context"
	"errors"
	"log"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"tailscale.com/net/socks5"
)

func (client *EasyConnectClient) socksServer() *socks5.Server {
	rules := &client.rules
	ipStack := client.ipStack
	selfAddr, validSelf := ipv4Address(client.clientIp)
	server := socks5.Server{
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {

			log.Printf("socks dial: %s", addr)

			ip, portString, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.Atoi(portString)
			if err != nil {
				return nil, errors.New("invalid port: " + portString)
			}

			var allowedPorts = []int{1, 65535} // [0] -> Min, [1] -> Max
			var useL3transport = true
			var hasDnsRule = false

			var target *net.IPAddr

			if rules.IsDomainRuleAvailable() {
				allowedPorts, useL3transport = rules.GetSingleDomainRule(ip)
			}

			if rules.IsDnsRuleAvailable() {
				var dnsRules string
				dnsRules, hasDnsRule = rules.GetSingleDnsRule(ip)

				if hasDnsRule {
					ip = dnsRules
				}
			}

			target, err = net.ResolveIPAddr("ip", ip)
			if err != nil {
				return nil, errors.New("resolve ip addr failed: " + ip)
			}

			if !useL3transport && rules.IsDomainRuleAvailable() {
				log.Printf("final ip: %s", target.IP.String())
				allowedPorts, useL3transport = rules.GetSingleDomainRule(target.IP.String())
			}

			if !useL3transport && rules.IsIpv4RuleAvailable() {
				if DebugDump {
					log.Printf("Ipv4Rule is available ")
				}
				for _, rule := range rules.GetIpv4Rules() {
					if rule.CIDR {
						_, cidr, parseErr := net.ParseCIDR(rule.Rule)
						if parseErr != nil {
							continue
						}
						if DebugDump {
							log.Printf("Cidr test: %s %s %v", target.IP, rule.Rule, cidr.Contains(target.IP))
						}

						if cidr.Contains(target.IP) {
							if DebugDump {
								log.Printf("Cidr matched: %s %s", target.IP, rule.Rule)
							}

							useL3transport = true
							allowedPorts = rule.Ports
						}
					} else {
						if DebugDump {
							log.Printf("raw match test: %s %s", target.IP, rule.Rule)
						}

						ip1 := net.ParseIP(strings.Split(rule.Rule, "~")[0])
						ip2 := net.ParseIP(strings.Split(rule.Rule, "~")[1])

						if bytes.Compare(target.IP, ip1) >= 0 && bytes.Compare(target.IP, ip2) <= 0 {
							if DebugDump {
								log.Printf("raw matched: %s %s", ip1, ip2)
							}

							useL3transport = true
							allowedPorts = rule.Ports
						}
					}
				}
			}

			if rules.IsDomainRuleAvailable() {
				allowAllWebSitesPorts, allowAllWebSites := rules.GetSingleDomainRule("*")

				if allowAllWebSites && len(allowAllWebSitesPorts) == 2 {
					if len(allowedPorts) != 2 {
						allowedPorts = allowAllWebSitesPorts
					}
					if allowAllWebSitesPorts[0] > 0 && allowAllWebSitesPorts[1] > 0 {
						allowedPorts = append([]int(nil), allowedPorts...)
						allowedPorts[0] = int(math.Min(float64(allowedPorts[0]), float64(allowAllWebSitesPorts[0])))
						allowedPorts[1] = int(math.Max(float64(allowedPorts[1]), float64(allowAllWebSitesPorts[1])))

						useL3transport = true
					}
				}
			}

			log.Printf("Addr: %s, AllowedPorts: %v, useL3transport: %v, useCustomDns: %v, ResolvedIp: %s", addr, allowedPorts, useL3transport, hasDnsRule, ip)

			if (!useL3transport && hasDnsRule) || (useL3transport && len(allowedPorts) == 2 && port >= allowedPorts[0] && port <= allowedPorts[1]) {
				if network != "tcp" {
					return nil, errors.New("only support tcp")
				}

				targetAddr, validTarget := ipv4Address(target.IP)
				if !validSelf || !validTarget {
					return nil, errors.New("VPN requires IPv4 addresses")
				}
				addrTarget := tcpip.FullAddress{
					NIC:  defaultNIC,
					Port: uint16(port),
					Addr: targetAddr,
				}

				bind := tcpip.FullAddress{
					NIC:  defaultNIC,
					Addr: selfAddr,
				}

				return gonet.DialTCPWithBind(ctx, ipStack, bind, addrTarget, header.IPv4ProtocolNumber)
			}
			goDialer := &net.Dialer{}
			goDial := goDialer.DialContext

			log.Printf("skip: %s", addr)

			return goDial(ctx, network, addr)
		},
	}

	return &server
}

// Closing a listener alone does not close accepted clients. Retain them until
// the SOCKS handler finishes or the entire login is replaced.
type sessionListener struct {
	net.Listener
	clients sync.Map
}
type sessionConn struct {
	net.Conn
	owner *sessionListener
}

func (l *sessionListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	client := &sessionConn{conn, l}
	l.clients.Store(client, struct{}{})
	return client, nil
}
func (c *sessionConn) Close() error {
	c.owner.clients.Delete(c)
	return c.Conn.Close()
}

func serveTunnel(listener net.Listener, server *socks5.Server, run func(context.Context) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tracked := &sessionListener{Listener: listener}
	served := make(chan error, 1)
	go func() {
		served <- server.Serve(tracked)
		cancel()
	}()
	log.Printf(">>>SOCKS5 SERVER listening on<<<: %s", listener.Addr())
	err := run(ctx)
	cancel()
	listener.Close()
	serveErr := <-served
	tracked.clients.Range(func(key, value any) bool {
		key.(*sessionConn).Close()
		return true
	})
	if serveErr != nil && !errors.Is(serveErr, net.ErrClosed) {
		return serveErr
	}
	return err
}
