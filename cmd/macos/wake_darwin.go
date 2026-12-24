package main

import (
	"bytes"
	"context"
	"net"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Protomothis/smartthings-pc-control/internal/logx"
	"github.com/Protomothis/smartthings-pc-control/service/status"
)

// The Edge driver repeats WoL at 2s and 5s on both ports. One socket is
// enough to catch a retry while macOS is running with the display asleep.
func (a *agent) watchWake(ctx context.Context) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: 9})
	if err != nil {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{Port: 7})
		if err != nil {
			logx.Printf("Automatic display wake unavailable: %v", err)
			return
		}
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	var handled time.Time
	var packet [103]byte // One extra byte to reject oversized datagrams.
	for {
		n, src, err := conn.ReadFromUDPAddrPort(packet[:])
		if err != nil {
			return
		}
		hub, ok := a.api.HubLastSeen()
		if n != 102 || !ok || !src.Addr().IsPrivate() || src.Addr().String() != hub.IP {
			continue
		}
		tv, err := unix.SysctlTimeval("kern.waketime")
		if err != nil {
			continue
		}
		woke := time.Unix(0, tv.Nano())
		if woke.Equal(handled) || !recentWake(woke) || !targetsMac(packet[:n], a.WoLScan().Adapters) {
			continue
		}
		handled = woke
		a.wakeDisplay(ctx, woke, hub.IP)
	}
}

func targetsMac(packet []byte, adapters []status.NetAdapter) bool {
	if len(packet) != 102 || !bytes.Equal(packet[:6], []byte{255, 255, 255, 255, 255, 255}) {
		return false
	}
	for _, adapter := range adapters {
		mac, err := net.ParseMAC(adapter.MacAddress)
		if err == nil && bytes.Equal(packet[6:], bytes.Repeat(mac, 16)) {
			return true
		}
	}
	return false
}

func recentWake(woke time.Time) bool {
	age := time.Since(woke)
	return age >= 0 && age < 15*time.Second
}

// WoL carries no secret. Also require an authenticated request from the
// same hub after this wake. Its first status poll can follow the packet.
func (a *agent) wakeDisplay(ctx context.Context, woke time.Time, ip string) {
	for ctx.Err() == nil && recentWake(woke) {
		if hub, ok := a.api.HubLastSeen(); ok && hub.IP == ip && !hub.At.Before(woke) {
			if last := a.last.Get(); last.At.After(woke) && (last.Command == "turnscreenoff" || last.Command == "turnscreenon") {
				return
			}
			a.execute(ctx, "turnscreenon", systemActions["turnscreenon"])
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}
