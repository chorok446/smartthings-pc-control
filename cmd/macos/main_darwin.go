package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/Protomothis/smartthings-pc-control/internal/config"
	"github.com/Protomothis/smartthings-pc-control/internal/logx"
	"github.com/Protomothis/smartthings-pc-control/service/stapi"
	"github.com/Protomothis/smartthings-pc-control/service/status"
)

// The GUI owns stdin. The first line is private configuration, subsequent
// lines are local controls. EOF also stops the agent if the GUI crashes.
type settings struct {
	ID             string `json:"id"`
	Secret         string `json:"secret"`
	Hub            string `json:"hub"`
	AllowPower     bool   `json:"allowPower"`
	LockAllowed    bool   `json:"lockAllowed"`
	ImmediateSleep bool   `json:"immediateSleep"`
}

var validID = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var validSecret = regexp.MustCompile(`^[!-~]{12,64}$`)

func (p settings) config() (config.Config, error) {
	cfg := config.Default()
	if !validID.MatchString(p.ID) || !validSecret.MatchString(p.Secret) {
		return cfg, errors.New("invalid configuration")
	}
	cfg.Secret = p.Secret
	cfg.Telemetry.Enabled = false
	if p.Hub != "" {
		ip, err := netip.ParseAddr(p.Hub)
		if err != nil || !ip.Is4() || !ip.IsPrivate() {
			return cfg, errors.New("invalid hub address")
		}
		cfg.SmartThings.AllowedHubs = []string{p.Hub}
	}
	return cfg, nil
}

// Limit the HTTP surface (including the public description) to private
// IPv4 clients and loopback. The shared handler enforces hub IP and secret.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err := netip.ParseAddrPort(r.RemoteAddr)
		ip := from.Addr().Unmap()
		if err != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) {
			http.Error(w, "private network only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Only non-sensitive, presentation-ready state crosses the stdout pipe.
type snapshot struct {
	Error         string                 `json:"error,omitempty"`
	Interfaces    []status.SSDPInterface `json:"interfaces,omitempty"`
	SearchIP      string                 `json:"searchIP,omitempty"`
	SearchAt      int64                  `json:"searchAt,omitempty"`
	Hub           string                 `json:"hub,omitempty"`
	Scheduled     string                 `json:"scheduled,omitempty"`
	At            int64                  `json:"at,omitempty"`
	Failed        string                 `json:"failed,omitempty"`
	SleepDisabled bool                   `json:"sleepDisabled"`
	LastCommand   string                 `json:"lastCommand,omitempty"`
	LastAt        int64                  `json:"lastAt,omitempty"`
	Rejected      bool                   `json:"rejected,omitempty"`
	Awake         bool                   `json:"awake"`
}

func (a *agent) snapshot() snapshot {
	s := snapshot{Awake: a.awake.View().On, Failed: a.failure.Get()}
	s.SleepDisabled = a.sleepDisabled.Get()
	last := a.last.Get()
	if denied := a.blocked.Get(); denied.at.After(last.At) {
		s.LastCommand, s.LastAt, s.Rejected = denied.name, denied.at.Unix(), true
	} else if last.Command != "" {
		s.LastCommand, s.LastAt = last.Command, last.At.Unix()
	}
	s.Interfaces = privateInterfaces(a.api.SSDPInterfaces())
	if search, ok := a.api.LastDeviceSearch(); ok {
		s.SearchIP, s.SearchAt = search.IP, search.At.Unix()
	}
	if h, ok := a.api.HubLastSeen(); ok && time.Since(h.At) < status.HubStale {
		s.Hub = h.IP
	}
	if t, ok := a.timer.Current(); ok {
		s.Scheduled = t.Command
		s.At = t.ExecuteAt.Unix()
	}
	return s
}

func privateInterfaces(all []status.SSDPInterface) []status.SSDPInterface {
	var private []status.SSDPInterface
	for _, nic := range all {
		if net.ParseIP(nic.IP).IsPrivate() {
			private = append(private, nic)
		}
	}
	return private
}

// macOS may let us open UDP before the user answers the Local Network
// prompt but leave those sockets unable to receive. Retry silent listeners
// during startup and watch for later changes to the network.
type discoveryRetry struct {
	next, scanAt time.Time
	delay        time.Duration
	addresses    map[string]string
}

func (r *discoveryRetry) reset(now time.Time, bound []status.SSDPInterface) {
	r.addresses = make(map[string]string, len(bound))
	for _, nic := range bound {
		r.addresses[nic.Name] = nic.IP
	}
	r.scanAt = now.Add(10 * time.Second)
	r.delay = 4 * time.Second
	r.next = now.Add(r.delay)
}

func (r *discoveryRetry) due(now time.Time, received bool, scan func() (map[string]string, error)) bool {
	// At login Ethernet can receive packets before Wi-Fi has an address.
	// Compare candidates, not successful joins, so a refused join settles.
	if !now.Before(r.scanAt) {
		r.scanAt = now.Add(10 * time.Second)
		if ips, err := scan(); err == nil && !maps.Equal(ips, r.addresses) {
			r.addresses = ips
			return true
		}
	}
	if received || r.delay > time.Minute || now.Before(r.next) {
		return false
	}
	r.delay *= 2
	r.next = now.Add(r.delay)
	return true
}

func initLog() {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dir := filepath.Join(home, "Library", "Logs", "SmartThingsPCControl")
		if os.MkdirAll(dir, 0o700) == nil {
			logx.Init(dir)
		}
	}
	if logx.Path() == "" {
		logx.InitWriter(os.Stderr)
	}
}

func main() {
	initLog()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if code := serve(ctx, os.Stdin, os.Stdout, net.Listen, runSystem); code != "" {
		_ = json.NewEncoder(os.Stdout).Encode(snapshot{Error: code})
		os.Exit(1)
	}
}

type listenFunc func(string, string) (net.Listener, error)

func serve(parent context.Context, in io.Reader, out io.Writer, listen listenFunc, run runner) string {
	lines := bufio.NewScanner(in)
	var p settings
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &p) != nil {
		return "config"
	}
	cfg, err := p.config()
	if err != nil {
		return "config"
	}
	ln, err := listen("tcp4", ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		return "listen"
	}
	defer ln.Close()
	// A loopback listener exercises the GUI protocol without advertising
	// a test server to nearby hubs.
	discover := !ln.Addr().(*net.TCPAddr).IP.IsLoopback()
	ctx, cancel := context.WithCancel(parent)
	a := newAgent(ctx, cfg, p.ID, p.AllowPower, run)
	a.lockAllowed.Set(p.LockAllowed)
	a.immediateSleep = p.ImmediateSleep
	a.bus.Start(nil, a.api.PushTap)
	defer a.bus.Stop()
	defer a.awake.TurnOff()
	defer a.timer.End("app_stop", false)
	server := &http.Server{Handler: localOnly(a.api.Handler()), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	defer server.Close()
	stopped := make(chan struct{})
	go func() { _ = server.Serve(ln); close(stopped) }()
	var retry discoveryRetry
	restartDiscovery := func() {
		a.api.StopSSDP()
		a.api.StartSSDP()
		a.api.ResetWoLCache()
	}
	if discover {
		a.api.StartSSDP()
		retry.reset(time.Now(), a.api.SSDPInterfaces())
		defer a.api.StopSSDP()
		go a.watchWake(ctx)
	}
	defer cancel()
	controls := make(chan string)
	go func() {
		defer close(controls)
		for lines.Scan() {
			select {
			case controls <- lines.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			a.refresh(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	encoder := json.NewEncoder(out)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var prev snapshot
	for first := true; ; first = false {
		s := a.snapshot()
		if first || !reflect.DeepEqual(s, prev) {
			if encoder.Encode(s) != nil {
				return ""
			}
			prev = s
		}
		select {
		case <-ctx.Done():
			return ""
		case <-stopped:
			return "listen"
		case now := <-tick.C:
			if discover {
				if !a.api.SSDPRunning() {
					a.api.StartSSDP()
					retry.reset(now, a.api.SSDPInterfaces())
				} else if retry.due(now, a.api.SSDPReceived(), stapi.SSDPAddresses) {
					restartDiscovery()
				}
			}
		case line, ok := <-controls:
			if !ok {
				return ""
			}
			switch line {
			case "lock-allowed", "lock-denied":
				a.lockAllowed.Set(line == "lock-allowed")
			case "cancel":
				a.timer.End("macOS", false)
			case "awakeoff":
				a.awake.TurnOff()
			case "wake", "rediscover":
				if discover {
					restartDiscovery()
					retry.reset(time.Now(), a.api.SSDPInterfaces())
				}
				if line == "wake" {
					a.display.Set("unknown")
					a.bus.Emit("power", "resumed", nil)
				}
			}
		}
	}
}
