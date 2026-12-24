package main

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Protomothis/smartthings-pc-control/internal/logx"
)

// The Edge driver sends its magic packet at 0, 2 and 5 seconds to ports 7
// and 9. The first packet wakes the Mac with the display off (a dark wake
// that falls back asleep after ~25s); a retry reaches this socket once macOS
// is running. One socket is enough.
//
// On 10GbE Macs, the wired NIC resets its link on wake and configd removes
// its IPv4 address for ~7s while Wi-Fi is already receiving the 2s and 5s
// broadcast retries. Match against all local en* hardware MACs (including
// any seen before sleep), regardless of link or IP state, and require the
// source IP of the hub that has already authenticated with the secret.
const wakeRepeat = 10 * time.Second

type wakeTracker struct {
	handled  time.Time
	macs     []net.HardwareAddr
	scan     func() []net.HardwareAddr
	waketime func() (time.Time, bool)
}

func newWakeTracker() *wakeTracker {
	t := &wakeTracker{scan: localEthernetMACs, waketime: kernelWakeTime}
	t.refreshMACs()
	return t
}

func (t *wakeTracker) refreshMACs() {
	for _, mac := range t.scan() {
		if len(mac) != 6 || isZeroMAC(mac) {
			continue
		}
		if !slices.ContainsFunc(t.macs, func(existing net.HardwareAddr) bool {
			return bytes.Equal(existing, mac)
		}) {
			t.macs = append(t.macs, bytes.Clone(mac))
		}
	}
}

func isZeroMAC(mac net.HardwareAddr) bool {
	for _, b := range mac {
		if b != 0 {
			return false
		}
	}
	return true
}

func localEthernetMACs() []net.HardwareAddr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	return filterEthernetMACs(ifaces)
}

func filterEthernetMACs(ifaces []net.Interface) []net.HardwareAddr {
	var macs []net.HardwareAddr
	for _, iface := range ifaces {
		if strings.HasPrefix(iface.Name, "en") && len(iface.HardwareAddr) == 6 && !isZeroMAC(iface.HardwareAddr) {
			macs = append(macs, bytes.Clone(iface.HardwareAddr))
		}
	}
	return macs
}

func kernelWakeTime() (time.Time, bool) {
	tv, err := unix.SysctlTimeval("kern.waketime")
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, tv.Nano()), true
}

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
	tracker := newWakeTracker()
	logx.Printf("Listening for wake packets on %s (%d local MACs)", conn.LocalAddr(), len(tracker.macs))

	var packet [103]byte // One extra byte to reject oversized datagrams.
	for {
		n, src, err := conn.ReadFromUDPAddrPort(packet[:])
		if err != nil {
			return
		}
		a.onWakePacket(ctx, tracker, packet[:n], src.Addr().Unmap(), time.Now())
	}
}

// onWakePacket lights the display for the first packet of a hub's wake and
// reports whether it did.
func (a *agent) onWakePacket(ctx context.Context, tracker *wakeTracker, packet []byte, from netip.Addr, now time.Time) bool {
	if len(packet) != 102 || !bytes.Equal(packet[:6], []byte{255, 255, 255, 255, 255, 255}) {
		return false
	}
	tracker.refreshMACs()
	if !targetsMac(packet, tracker.macs) {
		return false
	}
	if !a.trustedHub(from) {
		hub, _ := a.api.HubLastSeen()
		logx.Printf("Ignored wake packet from %s (authenticated hub %q)", from, hub.IP)
		return false
	}
	if !tracker.handled.IsZero() && now.Sub(tracker.handled) >= 0 && now.Sub(tracker.handled) < wakeRepeat {
		if woke, ok := tracker.waketime(); !ok || !woke.After(tracker.handled) {
			return false // A retry of a wake already handled.
		}
	}
	tracker.handled = now
	logx.Printf("Wake packet from hub %s (%s)", from, wakeInfo())
	a.wakeDisplay(ctx)
	return true
}

// trustedHub: the packet carries no secret, so require the address of a hub
// that has authenticated before.
func (a *agent) trustedHub(ip netip.Addr) bool {
	hub, ok := a.api.HubLastSeen()
	return ok && ip.Is4() && ip.IsPrivate() && ip.String() == hub.IP
}

func targetsMac(packet []byte, macs []net.HardwareAddr) bool {
	if len(packet) != 102 || !bytes.Equal(packet[:6], []byte{255, 255, 255, 255, 255, 255}) {
		return false
	}
	for _, mac := range macs {
		if len(mac) == 6 && bytes.Equal(packet[6:], bytes.Repeat(mac, 16)) {
			return true
		}
	}
	return false
}

// wakeInfo is only for the log: when and why macOS last woke.
func wakeInfo() string {
	reason, _ := unix.Sysctl("kern.wakereason")
	woke, ok := kernelWakeTime()
	if !ok {
		return "wake time unknown, reason " + reason
	}
	age := time.Since(woke).Round(100 * time.Millisecond)
	return "woke " + age.String() + " ago, reason " + reason
}

// Lighting the display also turns a dark wake into a full wake. On a Mac
// that is already awake it only resets the idle timer. Only the first
// packet of a wake gets here, so a "screen off" sent right after the wake
// is not undone by the driver's retries.
func (a *agent) wakeDisplay(ctx context.Context) {
	a.execute(ctx, "turnscreenon", systemActions["turnscreenon"])
}
