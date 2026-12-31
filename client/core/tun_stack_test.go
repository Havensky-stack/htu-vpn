package core

import (
	"bytes"
	"net"
	"net/netip"
	"sync"
	"testing"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

func TestIPv4Address(t *testing.T) {
	want := netip.MustParseAddr("192.0.2.9")
	for _, ip := range [][]byte{{192, 0, 2, 9}, net.ParseIP("192.0.2.9")} {
		if got, ok := ipv4Address(ip); !ok || got != want {
			t.Fatalf("address %x: got %v, %v", ip, got, ok)
		}
	}
	for _, ip := range [][]byte{nil, {1, 2, 3}, net.ParseIP("2001:db8::1")} {
		if _, ok := ipv4Address(ip); ok {
			t.Errorf("accepted %x", ip)
		}
	}
}

func TestStackAddressAndEndpoint(t *testing.T) {
	ep := &EasyConnectEndpoint{outbound: make(chan []byte, 1)}
	if ep.MTU() != defaultMTU || ep.IsAttached() {
		t.Fatal("unexpected initial endpoint state")
	}
	ep.SetMTU(1350)
	if ep.MTU() != 1350 {
		t.Fatal("MTU change lost")
	}
	s := SetupStack([]byte{192, 0, 2, 9}, ep)
	defer s.Destroy()
	prefix, err := s.GetMainNICAddress(defaultNIC, header.IPv4ProtocolNumber)
	if err != nil || prefix != netip.MustParsePrefix("192.0.2.9/32") || !ep.IsAttached() {
		t.Fatalf("unexpected NIC: %v, %v, attached %v", prefix, err, ep.IsAttached())
	}
}

func TestEndpointCopiesOutboundPacket(t *testing.T) {
	ep := &EasyConnectEndpoint{outbound: make(chan []byte, 1)}
	data := []byte{0x45, 0, 0, 20}
	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(data)})
	defer pkt.DecRef()
	var list stack.PacketBufferList
	list.PushBack(pkt)
	if n, err := ep.WritePackets(list); n != 1 || err != nil {
		t.Fatalf("write: %d, %v", n, err)
	}
	data[0] = 0
	select {
	case got := <-ep.outbound:
		if !bytes.Equal(got, []byte{0x45, 0, 0, 20}) {
			t.Fatalf("incorrect data: %x", got)
		}
	default:
		t.Fatal("missing packet")
	}
}

type packetSink struct{}

func (*packetSink) DeliverNetworkPacket(tcpip.NetworkProtocolNumber, *stack.PacketBuffer) {}
func (*packetSink) DeliverLinkPacket(tcpip.NetworkProtocolNumber, *stack.PacketBuffer)    {}

func TestEndpointReceiveWhileDetaching(t *testing.T) {
	ep := &EasyConnectEndpoint{}
	sink := &packetSink{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 500 {
			ep.WriteTo([]byte{0x45})
		}
	}()
	for range 500 {
		ep.Attach(sink)
		ep.Close()
	}
	wg.Wait()
	if ep.IsAttached() {
		t.Fatal("endpoint still attached after close")
	}
}
