package main

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"
)

func TestFilterEthernetMACs(t *testing.T) {
	wiredDown := net.HardwareAddr{0xd0, 0x11, 0xe5, 0xbe, 0x7e, 0x88}
	wifiUp := net.HardwareAddr{0x02, 0x11, 0x22, 0x33, 0x44, 0x55}
	bridge := net.HardwareAddr{0x02, 0xaa, 0xbb, 0xcc, 0xdd, 0xee}
	ifaces := []net.Interface{
		{Name: "lo0"},
		{Name: "en0", Flags: 0, HardwareAddr: wiredDown}, // Link resetting after wake, no FlagUp or IPv4 yet.
		{Name: "en1", Flags: net.FlagUp, HardwareAddr: wifiUp},
		{Name: "en2", Flags: net.FlagUp, HardwareAddr: net.HardwareAddr{0, 0, 0, 0, 0, 0}},
		{Name: "bridge0", Flags: net.FlagUp, HardwareAddr: bridge},
		{Name: "awdl0", Flags: net.FlagUp, HardwareAddr: bridge},
	}
	got := filterEthernetMACs(ifaces)
	if len(got) != 2 || !bytes.Equal(got[0], wiredDown) || !bytes.Equal(got[1], wifiUp) {
		t.Fatalf("unexpected ethernet MACs: %v", got)
	}
}

func TestWakeTarget(t *testing.T) {
	macs := []net.HardwareAddr{
		{0x02, 0x11, 0x22, 0x33, 0x44, 0x55},
		{0x02, 0x11, 0x22, 0x33, 0x44, 0x66},
	}
	packet := append(bytes.Repeat([]byte{255}, 6), bytes.Repeat([]byte{2, 17, 34, 51, 68, 102}, 16)...)
	if !targetsMac(packet, macs) || targetsMac(packet, macs[:1]) {
		t.Fatal("must match any local adapter and only a local adapter")
	}
	if targetsMac(packet[:101], macs) || targetsMac(append(packet, 0), macs) {
		t.Fatal("invalid length")
	}
	for _, offset := range []int{0, 6, 101} {
		bad := bytes.Clone(packet)
		bad[offset] ^= 1
		if targetsMac(bad, macs) {
			t.Fatalf("accepted corrupt byte at %d", offset)
		}
	}
}

func TestWakeDisplay(t *testing.T) {
	const hub = "192.168.1.8"
	var calls int
	a := makeAgent(t, false, func(_ context.Context, args ...string) ([]byte, error) {
		if !slices.Equal(args, []string{caffeinate, "-u", "-t", "1"}) {
			t.Errorf("unexpected command %v", args)
		}
		calls++
		return nil, nil
	})
	wired := net.HardwareAddr{0xd0, 0x11, 0xe5, 0xbe, 0x7e, 0x88}
	wifi := net.HardwareAddr{0x02, 0x11, 0x22, 0x33, 0x44, 0x55}
	current := []net.HardwareAddr{wired, wifi}
	now := time.Date(2026, 12, 24, 9, 34, 19, 0, time.Local)
	woke := now.Add(-2 * time.Second)
	tracker := &wakeTracker{
		scan:     func() []net.HardwareAddr { return current },
		waketime: func() (time.Time, bool) { return woke, true },
	}
	tracker.refreshMACs()

	// Simulate wired NIC temporarily absent or resetting while Wi-Fi receives the retry.
	current = []net.HardwareAddr{wifi}
	packet := append(bytes.Repeat([]byte{255}, 6), bytes.Repeat(wired, 16)...)
	other := append(bytes.Repeat([]byte{255}, 6), bytes.Repeat([]byte{2, 0, 0, 0, 0, 1}, 16)...)
	from := netip.MustParseAddr(hub)

	if a.onWakePacket(t.Context(), tracker, packet, from, now) {
		t.Fatal("woke the display before the hub authenticated")
	}
	command(t, a, `{"command":"ping"}`, 200)
	if a.onWakePacket(t.Context(), tracker, other, from, now) {
		t.Fatal("accepted a packet for another machine")
	}
	if a.onWakePacket(t.Context(), tracker, packet, netip.MustParseAddr("192.168.1.9"), now) {
		t.Fatal("accepted a packet from another host")
	}
	if !a.onWakePacket(t.Context(), tracker, packet, from, now) || calls != 1 || a.Display() != "on" {
		t.Fatal("expected one display wake for the hub's packet targeting the wired NIC")
	}
	// The driver repeats the packet at 2s and 5s, on two ports and across interfaces.
	for _, d := range []time.Duration{0, 2 * time.Second, 5 * time.Second} {
		if a.onWakePacket(t.Context(), tracker, packet, from, now.Add(d)) {
			t.Fatalf("retry after %v woke the display again", d)
		}
	}
	// A new system sleep/wake inside wakeRepeat must still light the display.
	woke = now.Add(4 * time.Second)
	if !a.onWakePacket(t.Context(), tracker, packet, from, now.Add(6*time.Second)) || calls != 2 {
		t.Fatal("a new wake after another sleep cycle must light the display")
	}
	// Without a new system sleep (e.g. display-only sleep), a later wake after wakeRepeat also works.
	if !a.onWakePacket(t.Context(), tracker, packet, from, now.Add(6*time.Second+wakeRepeat)) || calls != 3 {
		t.Fatal("a later wake after cooldown must light the display again")
	}
}
