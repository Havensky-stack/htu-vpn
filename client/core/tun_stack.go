package core

import (
	"net/netip"
	"sync"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

const defaultNIC tcpip.NICID = 1
const defaultMTU uint32 = 1400

var _ stack.LinkEndpoint = (*EasyConnectEndpoint)(nil)

// EasyConnectEndpoint carries raw IPv4 packets without a link-layer header.
type EasyConnectEndpoint struct {
	mu         sync.RWMutex
	mtu        uint32
	linkAddr   tcpip.LinkAddress
	dispatcher stack.NetworkDispatcher
	outbound   chan []byte
}

func (ep *EasyConnectEndpoint) MTU() uint32 {
	ep.mu.RLock()
	defer ep.mu.RUnlock()
	if ep.mtu == 0 {
		return defaultMTU
	}
	return ep.mtu
}

func (ep *EasyConnectEndpoint) SetMTU(mtu uint32) {
	ep.mu.Lock()
	ep.mtu = mtu
	ep.mu.Unlock()
}

func (ep *EasyConnectEndpoint) MaxHeaderLength() uint16 {
	return 0
}

func (ep *EasyConnectEndpoint) LinkAddress() tcpip.LinkAddress {
	ep.mu.RLock()
	defer ep.mu.RUnlock()
	return ep.linkAddr
}

func (ep *EasyConnectEndpoint) SetLinkAddress(addr tcpip.LinkAddress) {
	ep.mu.Lock()
	ep.linkAddr = addr
	ep.mu.Unlock()
}

func (ep *EasyConnectEndpoint) Capabilities() stack.LinkEndpointCapabilities {
	return stack.CapabilityNone
}

func (ep *EasyConnectEndpoint) Attach(dispatcher stack.NetworkDispatcher) {
	ep.mu.Lock()
	ep.dispatcher = dispatcher
	ep.mu.Unlock()
}

func (ep *EasyConnectEndpoint) IsAttached() bool {
	return ep.attachedDispatcher() != nil
}

func (ep *EasyConnectEndpoint) attachedDispatcher() stack.NetworkDispatcher {
	ep.mu.RLock()
	defer ep.mu.RUnlock()
	return ep.dispatcher
}

func (ep *EasyConnectEndpoint) Wait() {}

func (ep *EasyConnectEndpoint) ARPHardwareType() header.ARPHardwareType {
	return header.ARPHardwareNone
}

func (ep *EasyConnectEndpoint) AddHeader(*stack.PacketBuffer)     {}
func (*EasyConnectEndpoint) ParseHeader(*stack.PacketBuffer) bool { return true }

// The VPN session owns the connection and outbound queue, not the NIC.
func (*EasyConnectEndpoint) SetOnCloseAction(func()) {}
func (ep *EasyConnectEndpoint) Close()               { ep.Attach(nil) }

func (ep *EasyConnectEndpoint) WritePackets(list stack.PacketBufferList) (int, tcpip.Error) {
	for _, packetBuffer := range list.AsSlice() {
		var buf []byte
		for _, t := range packetBuffer.AsSlices() {
			buf = append(buf, t...)
		}

		// Never block the stack on a failed TX connection. TCP will retransmit.
		select {
		case ep.outbound <- buf:
		default:
		}
	}
	return list.Len(), nil
}

func (ep *EasyConnectEndpoint) WriteTo(buf []byte) {
	if dispatcher := ep.attachedDispatcher(); dispatcher != nil {
		packetBuffer := stack.NewPacketBuffer(stack.PacketBufferOptions{
			Payload: buffer.MakeWithData(append([]byte(nil), buf...)),
		})
		dispatcher.DeliverNetworkPacket(header.IPv4ProtocolNumber, packetBuffer)
		packetBuffer.DecRef()
	}
}

// Both 4-byte VPN addresses and IPv4-mapped resolver results are valid.
func ipv4Address(ip []byte) (netip.Addr, bool) {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return netip.Addr{}, false
	}
	addr = addr.Unmap()
	return addr, addr.Is4()
}

func SetupStack(ip []byte, endpoint *EasyConnectEndpoint) *stack.Stack {
	addr, ok := ipv4Address(ip)
	if !ok {
		panic("SetupStack requires a valid IPv4 address")
	}

	// init IP stack
	ipStack := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
		HandleLocal:        true,
	})

	// create NIC associated to the endpoint
	err := ipStack.CreateNIC(defaultNIC, endpoint)
	if err != nil {
		panic(err)
	}

	// assign ip
	protoAddr := tcpip.ProtocolAddress{
		AddressWithPrefix: netip.PrefixFrom(addr, 32),
		Protocol:          ipv4.ProtocolNumber,
	}

	err = ipStack.AddProtocolAddress(defaultNIC, protoAddr, stack.AddressProperties{})
	if err != nil {
		panic(err)
	}

	// other settings
	sOpt := tcpip.TCPSACKEnabled(true)
	ipStack.SetTransportProtocolOption(tcp.ProtocolNumber, &sOpt)
	cOpt := tcpip.CongestionControlOption("cubic")
	ipStack.SetTransportProtocolOption(tcp.ProtocolNumber, &cOpt)
	ipStack.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: defaultNIC})

	return ipStack
}
