package main

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Protomothis/smartthings-pc-control/service/status"
)

func TestWakeTarget(t *testing.T) {
	adapters := []status.NetAdapter{{MacAddress: "02-11-22-33-44-55"}, {MacAddress: "02-11-22-33-44-66"}}
	packet := append(bytes.Repeat([]byte{255}, 6), bytes.Repeat([]byte{2, 17, 34, 51, 68, 102}, 16)...)
	if !targetsMac(packet, adapters) || targetsMac(packet, adapters[:1]) {
		t.Fatal("must match any local adapter and only a local adapter")
	}
	if targetsMac(packet[:101], adapters) || targetsMac(append(packet, 0), adapters) {
		t.Fatal("invalid length")
	}
	for _, offset := range []int{0, 6, 101} {
		bad := bytes.Clone(packet)
		bad[offset] ^= 1
		if targetsMac(bad, adapters) {
			t.Fatalf("accepted corrupt byte at %d", offset)
		}
	}
}

func TestWakeDisplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hub = "192.168.1.8"
		var calls int
		a := makeAgent(t, false, func(_ context.Context, args ...string) ([]byte, error) {
			if !slices.Equal(args, []string{caffeinate, "-u", "-t", "1"}) {
				t.Errorf("unexpected command %v", args)
			}
			calls++
			return nil, nil
		})
		command(t, a, `{"command":"ping"}`, 200)
		time.Sleep(time.Hour)
		woke := time.Now()
		go a.wakeDisplay(t.Context(), woke, hub)
		time.Sleep(time.Second)
		synctest.Wait()
		if a.Display() != "unknown" {
			t.Fatal("woke display before a fresh authenticated request")
		}
		command(t, a, `{"command":"ping"}`, 200)
		time.Sleep(time.Second)
		synctest.Wait()
		if calls != 1 || a.Display() != "on" {
			t.Fatal("expected a single screen wake after reconnection")
		}
		a.wakeDisplay(t.Context(), woke, "192.168.1.9")
		a.wakeDisplay(t.Context(), woke, hub)
		a.wakeDisplay(t.Context(), time.Now().Add(time.Second), hub)
		a.wakeDisplay(t.Context(), time.Now(), hub)
		if calls != 1 {
			t.Fatal("accepted wrong hub, expired wake or stale authentication")
		}
		woke = time.Now()
		time.Sleep(time.Second)
		command(t, a, `{"command":"ping"}`, 200)
		hubCommands{a}.Record("turnscreenoff", hub)
		a.wakeDisplay(t.Context(), woke, hub)
		if calls != 1 {
			t.Fatal("overrode a newer display command")
		}
	})
}
