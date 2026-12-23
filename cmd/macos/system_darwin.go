package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Protomothis/smartthings-pc-control/internal/logx"
	"github.com/Protomothis/smartthings-pc-control/service/status"
)

// Only fixed commands can reach the OS. Never put hub text in AppleScript.
const osascript = "/usr/bin/osascript"
const pmset = "/usr/bin/pmset"
const caffeinate = "/usr/bin/caffeinate"

// The bundled Swift executable posts the lock shortcut after checking its
// own permission. Never resolve a replacement program on PATH.
func lockHelper() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "PCControl")
}

var systemActions = map[string][]string{
	"shutdown":      {osascript, "-e", `tell application "System Events" to shut down`},
	"restart":       {osascript, "-e", `tell application "System Events" to restart`},
	"lock":          {lockHelper(), "--lock-screen"},
	"suspend":       {pmset, "sleepnow"},
	"turnscreenoff": {pmset, "displaysleepnow"},
	"turnscreenon":  {caffeinate, "-u", "-t", "1"},
}

type runner func(context.Context, ...string) ([]byte, error)

func runSystem(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, args[0], args[1:]...).Output()
}

func (a *agent) execute(parent context.Context, name string, args []string) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	// Permissions or energy settings may change while a timer is running.
	if (name == "suspend" && a.checkSleep(ctx)) || (name == "lock" && !a.lockAllowed.Get()) {
		a.failure.Set(name)
		a.bus.Emit("system", "exec_failed", map[string]string{"command": name})
		return
	}
	if name == "suspend" || name == "shutdown" || name == "restart" {
		a.bus.Emit("power", "stopping", map[string]string{"reason": name})
	}
	if _, err := a.run(ctx, args...); err != nil {
		logx.Printf("%s failed: %v", name, err)
		a.failure.Set(name)
		a.bus.Emit("system", "exec_failed", map[string]string{"command": name})
		if name == "suspend" || name == "shutdown" || name == "restart" {
			a.bus.Emit("power", "resumed", nil)
		}
		return
	}
	a.failure.Set("")
	if name == "turnscreenoff" || name == "turnscreenon" {
		state := strings.TrimPrefix(name, "turnscreen")
		if a.display.Set(state) {
			a.bus.EmitDevice("display", "changed", map[string]string{"display": state})
		}
	}
}

// The idle timer ("sleep 0") is independent of the global SleepDisabled
// switch. Only the latter blocks a software request to sleep immediately.
func parseSleepDisabled(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "SleepDisabled" {
			return fields[1] == "1"
		}
	}
	return false
}

func (a *agent) checkSleep(parent context.Context) bool {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	if out, err := a.run(ctx, pmset, "-g"); err == nil {
		a.sleepDisabled.Set(parseSleepDisabled(string(out)))
	}
	return a.sleepDisabled.Get()
}

var batteryLine = regexp.MustCompile(`InternalBattery[^\n]*?([0-9]{1,3})%;\s*([^;\n]+)`)

// pmset can also list a UPS. Only the internal battery belongs in the
// driver's laptop profile. "discharging" and "not charging" are not charging.
func parseBattery(output string) status.Battery {
	b := status.Battery{Percent: -1, AC: strings.Contains(output, "'AC Power'")}
	m := batteryLine.FindStringSubmatch(output)
	if m == nil {
		return b
	}
	pct, err := strconv.Atoi(m[1])
	if err != nil || pct > 100 {
		return b
	}
	b.Present, b.Percent, b.Charging = true, pct, strings.TrimSpace(m[2]) == "charging"
	return b
}

func (a *agent) refresh(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	a.checkSleep(ctx)
	if out, err := a.run(ctx, pmset, "-g", "batt"); err == nil {
		if a.battery.Set(parseBattery(string(out))) {
			a.bus.EmitDevice("battery", "changed", nil)
		}
	}
	a.audio.refresh(ctx)
}
