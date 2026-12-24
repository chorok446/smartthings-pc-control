// Command stpc-agent serves the existing SmartThings protocol while the
// signed-in user has enabled remote control in the macOS app.
package main

import (
	"context"
	"net"
	"os"
	"strings"
	"time"

	"github.com/Protomothis/smartthings-pc-control/internal/config"
	"github.com/Protomothis/smartthings-pc-control/internal/logx"
	"github.com/Protomothis/smartthings-pc-control/service/action"
	"github.com/Protomothis/smartthings-pc-control/service/core"
	"github.com/Protomothis/smartthings-pc-control/service/devstate"
	"github.com/Protomothis/smartthings-pc-control/service/power"
	"github.com/Protomothis/smartthings-pc-control/service/session"
	"github.com/Protomothis/smartthings-pc-control/service/stapi"
	"github.com/Protomothis/smartthings-pc-control/service/status"
)

var Version = "dev"

type blockedRequest struct {
	name string
	at   time.Time
}

type agent struct {
	id, name       string
	immediateSleep bool
	run            runner
	api            *stapi.Server
	bus            core.Notifier
	engine         core.Engine
	timer          power.Scheduler
	last           core.LastCommand
	blocked        devstate.Value[blockedRequest]
	display        *devstate.Value[string]
	failure        *devstate.Value[string]
	sleepDisabled  devstate.Value[bool]
	lockAllowed    devstate.Value[bool]
	battery        *devstate.Value[status.Battery]
	audio          sound
	awake          keepAwake
}

func newAgent(ctx context.Context, cfg config.Config, id string, allowPower bool, run runner) *agent {
	name, _ := os.Hostname()
	a := &agent{
		id: id, name: strings.TrimSuffix(name, ".local"), run: run,
		display: devstate.NewValue("unknown"), failure: devstate.NewValue(""),
		battery: devstate.NewValue(devstate.UnknownBattery),
	}
	if a.name == "" {
		a.name = "Mac"
	}
	current := func() config.Config { return cfg }
	a.bus = core.Notifier{Config: current, Log: logx.Printf}
	a.audio = sound{run: run, bus: &a.bus}
	a.awake = keepAwake{bus: &a.bus, start: inhibitIdle}
	commands := map[string]core.Command{"ping": {}}
	for name, args := range systemActions {
		if !allowPower && (name == "shutdown" || name == "restart") {
			continue
		}
		commands[name] = core.Command{Execute: func() { a.execute(ctx, name, args) }}
	}
	a.timer = power.Scheduler{Lookup: core.LookupIn(commands), Log: logx.Printf, Hooks: core.SchedulerHooks(a.bus.Emit, nil)}
	a.engine = core.Engine{Commands: commands, Config: current, Schedule: a.timer.Schedule,
		Emit: a.bus.Emit, Log: logx.Printf, Last: &a.last}
	a.api = stapi.New(stapi.Deps{
		Config: current, Version: func() string { return Version },
		Emit: func(cat, kind string, fields map[string]string) { a.bus.Emit(cat, kind, fields) },
		Features: func(b status.Battery, _ config.Config) []string {
			features := []string{"awake", "audio"}
			if !a.sleepDisabled.Get() {
				features = append(features, "suspend")
			}
			if a.lockAllowed.Get() {
				features = append(features, "lock")
			}
			if b.Present {
				features = append(features, "battery")
			}
			return features
		},
		Supports: func(name string) bool {
			var allowed bool
			switch name {
			case "suspend":
				allowed = !a.checkSleep(ctx)
			case "lock":
				allowed = a.lockAllowed.Get()
			case "shutdown", "restart":
				allowed = allowPower
			case "forceshutdown", "hibernate", "preset", "notify":
				return false
			default:
				return !action.IsMedia(name) || action.IsAudio(name)
			}
			if !allowed {
				// Show the refusal locally without putting a rejected request in
				// the hub's last_command record or forwarding untrusted text.
				a.blocked.Set(blockedRequest{name, time.Now()})
			}
			return allowed
		},
		Status: a, Commands: hubCommands{a}, Awake: &a.awake, Media: &a.audio,
	})
	return a
}

type hubCommands struct{ a *agent }

func (c hubCommands) Known(name string) bool { return c.a.engine.Known(name) }
func (c hubCommands) Dispatch(name, from string, mode stapi.Mode) time.Duration {
	m := core.ModeDefault
	switch mode {
	case stapi.ModeGrace:
		m = core.ModeGrace
	case stapi.ModeImmediate:
		m = core.ModeImmediate
	case stapi.ModeDefault:
		if name == "suspend" && c.a.immediateSleep {
			m = core.ModeImmediate
		}
	}
	delay, _ := c.a.engine.Dispatch(name, from, power.OriginSmartThings, m)
	return delay
}
func (c hubCommands) Record(name, from string) {
	c.a.engine.Record(name, from, power.OriginSmartThings)
}
func (c hubCommands) Schedule(name string, d time.Duration) error {
	return c.a.timer.Schedule(name, d, power.OriginSmartThings)
}
func (c hubCommands) Cancel(by string) bool { _, ok := c.a.timer.End(by, false); return ok }

func (a *agent) MachineID() string                { return a.id }
func (a *agent) Hostname() string                 { return a.name }
func (a *agent) LastShutdownClean() bool          { return false }
func (a *agent) Update() status.Update            { return status.Update{} }
func (a *agent) Schedule() map[string]any         { return core.ScheduleView(&a.timer) }
func (a *agent) LastCommand() *status.LastCommand { return a.last.Block() }
func (a *agent) Display() string                  { return a.display.Get() }
func (a *agent) Session() (session.Info, error)   { return session.Info{}, session.ErrNoUserSession }
func (a *agent) IdleSeconds() (int64, bool)       { return 0, false }
func (a *agent) Battery() status.Battery          { return a.battery.Get() }
func (a *agent) Activity(config.Config) status.Activity {
	return status.Activity{Apps: []status.ActivityApp{}}
}
func (a *agent) Audio(config.Config) status.Audio { return a.audio.view() }
func (a *agent) Media(config.Config) status.Media { return status.Media{Status: "none"} }
func (a *agent) Telemetry() status.Telemetry      { return status.Telemetry{} }
func (a *agent) TrayConnected() bool              { return true }

// Offer a MAC for the hub's magic packet, without claiming a particular
// Mac, interface or sleep state can wake. No external IP lookup.
func (a *agent) WoLScan() status.WoLStatus {
	var result status.WoLStatus
	ifaces, err := net.Interfaces()
	if err != nil {
		return result
	}
	var ports map[string]net.HardwareAddr
	for _, i := range ifaces {
		if !strings.HasPrefix(i.Name, "en") || i.Flags&net.FlagUp == 0 {
			continue
		}
		mac := i.HardwareAddr
		if !isUsableMAC(mac) {
			if ports == nil {
				ports = readHardwarePortMACs()
				if ports == nil {
					ports = map[string]net.HardwareAddr{}
				}
			}
			mac = ports[i.Name]
		}
		if !isUsableMAC(mac) {
			continue
		}
		addrs, _ := i.Addrs()
		var ips []string
		for _, addr := range addrs {
			if ip, _, _ := net.ParseCIDR(addr.String()); ip.To4() != nil && ip.IsPrivate() {
				ips = append(ips, ip.String())
			}
		}
		if len(ips) > 0 {
			result.Adapters = append(result.Adapters, status.NetAdapter{
				Name: i.Name, MacAddress: config.NormalizeMAC(mac.String()),
				IPs: ips, Status: "Up", WoLUnknown: true,
			})
		}
	}
	return result
}
