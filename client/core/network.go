package core

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	"time"
)

type networkState struct {
	last      time.Time
	addresses string
}

func (s *networkState) changed(now time.Time, addresses string) bool {
	// Use wall time here: on some platforms the monotonic clock stops during sleep.
	changed := !s.last.IsZero() && (now.Unix()-s.last.Unix() >= 30 || s.addresses != addresses)
	s.last, s.addresses = now, addresses
	return changed
}

func watchNetwork(ctx context.Context, events chan<- struct{}) {
	var state networkState
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if addrs, err := net.InterfaceAddrs(); err == nil {
			var addresses []string
			for _, addr := range addrs {
				if network, ok := addr.(*net.IPNet); ok && network.IP.IsGlobalUnicast() {
					addresses = append(addresses, network.String())
				}
			}
			sort.Strings(addresses)
			if state.changed(time.Now(), strings.Join(addresses, ",")) {
				select {
				case events <- struct{}{}:
				default:
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

var errNetworkChanged = errors.New("本机网络地址变化或从睡眠恢复")

// Stop and join both directions before replacing a tunnel or its IP stack.
func runPair(parent context.Context, events <-chan struct{}, run func(context.Context, bool) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	results := make(chan error, 2)
	go func() { results <- run(ctx, true) }()
	go func() { results <- run(ctx, false) }()
	var err error
	waiting := 2
	select {
	case err = <-results:
		waiting--
	case <-parent.Done():
		err = parent.Err()
	case <-events:
		err = errNetworkChanged
	}
	cancel()
	for ; waiting > 0; waiting-- {
		<-results
	}
	return err
}
