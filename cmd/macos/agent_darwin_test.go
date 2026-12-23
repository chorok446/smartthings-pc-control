package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Protomothis/smartthings-pc-control/service/stapi"
	"github.com/Protomothis/smartthings-pc-control/service/status"
)

const testID = "8a36aeba-28ed-4388-b1ad-c97a80baf8c3"
const testSecret = "test-secret-1234"

func TestRejectConfigurationBeforeListening(t *testing.T) {
	for _, p := range []settings{
		{ID: testID}, {ID: testID, Secret: "short"}, {ID: testID, Secret: testSecret + "\n"},
		{ID: testID, Secret: strings.Repeat("a", 65)}, {ID: testID, Secret: testSecret, Hub: "0.0.0.0"},
		{ID: testID, Secret: testSecret, Hub: "not-an-ip"}, {ID: "invalid\r\nHeader", Secret: testSecret},
	} {
		if _, err := p.config(); err == nil {
			t.Errorf("accepted invalid configuration for %q", p.Hub)
		}
	}
	if got := serve(t.Context(), strings.NewReader("{}\n"), io.Discard, net.Listen, nil); got != "config" {
		t.Fatalf("empty settings: %q", got)
	}
}

func makeAgent(t *testing.T, power bool, run runner) *agent {
	t.Helper()
	cfg, err := (settings{ID: testID, Secret: testSecret, Hub: "192.168.1.8"}).config()
	if err != nil {
		t.Fatal(err)
	}
	if run == nil {
		run = func(context.Context, ...string) ([]byte, error) {
			t.Error("unexpected system command")
			return nil, errors.ErrUnsupported
		}
	}
	a := newAgent(t.Context(), cfg, testID, power, run)
	t.Cleanup(func() { a.timer.End("test", false) })
	return a
}

func request(t *testing.T, a *agent, method, path, body, ip, secret string, code int) string {
	t.Helper()
	r := httptest.NewRequest(method, "/st/v1/"+path, strings.NewReader(body))
	r.RemoteAddr = ip + ":5555"
	r.Header.Set("X-PC-Secret", secret)
	w := httptest.NewRecorder()
	localOnly(a.api.Handler()).ServeHTTP(w, r)
	if w.Code != code || strings.Contains(w.Body.String(), testSecret) {
		t.Fatalf("%s %s: got %d %s", method, path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func command(t *testing.T, a *agent, body string, code int) string {
	t.Helper()
	return request(t, a, "POST", "command", body, "192.168.1.8", testSecret, code)
}

func TestHub(t *testing.T) {
	a := makeAgent(t, false, nil)
	request(t, a, "GET", "description", "", "203.0.113.1", "", 403)
	desc := request(t, a, "GET", "description", "", "192.168.1.8", "", 200)
	if !strings.Contains(desc, testID) || !strings.Contains(desc, `"secret_set":true`) {
		t.Fatal(desc)
	}
	request(t, a, "GET", "status", "", "192.168.1.8", "", 401)
	request(t, a, "POST", "command", `{"command":"suspend","mode":"immediate"}`, "192.168.1.8", "wrong", 401)
	request(t, a, "GET", "status", "", "192.168.1.9", testSecret, 403)
	if a.snapshot().Hub != "" {
		t.Fatal("unverified hub shown connected")
	}
	var st stapi.Status
	data := request(t, a, http.MethodGet, "status", "", "192.168.1.8", testSecret, 200)
	if err := json.Unmarshal([]byte(data), &st); err != nil {
		t.Fatal(err)
	}
	if st.Platform != "darwin" || st.MachineID != testID || st.UptimeSeconds <= 0 || !slices.Contains(st.Features, "audio") || slices.Contains(st.Features, "media") || a.snapshot().Hub == "" {
		t.Fatal(data)
	}
	command(t, a, `{"command":"ping"}`, 200)
	command(t, a, `{"command":"shutdown","mode":"immediate"}`, 501)
	command(t, a, `{"command":"restart","minutes":10}`, 501)
	command(t, a, `{"command":"bogus"}`, 400)
}

func TestScheduleAndCancel(t *testing.T) {
	a := makeAgent(t, true, func(_ context.Context, args ...string) ([]byte, error) {
		if slices.Equal(args, []string{pmset, "-g"}) {
			return []byte("SleepDisabled 0"), nil
		}
		t.Errorf("unexpected action %v", args)
		return nil, errors.ErrUnsupported
	})
	command(t, a, `{"command":"shutdown"}`, 200)
	if s := a.snapshot(); s.Scheduled != "shutdown" || s.At < time.Now().Add(290*time.Second).Unix() {
		t.Fatal(s)
	}
	command(t, a, `{"command":"suspend","minutes":10}`, 200)
	if a.snapshot().Scheduled != "suspend" {
		t.Fatal("new schedule missing")
	}
	request(t, a, "DELETE", "schedule", "", "192.168.1.8", testSecret, 200)
	if a.snapshot().Scheduled != "" {
		t.Fatal("schedule was not cancelled")
	}
	for _, name := range []string{"forceshutdown", "hibernate", "playpause", "preset"} {
		command(t, a, `{"command":"`+name+`"}`, 501)
	}
	request(t, a, "POST", "notify", `{"text":"test"}`, "192.168.1.8", testSecret, 501)
}

func TestSleepDisabled(t *testing.T) {
	for _, tt := range []struct {
		text string
		want bool
	}{
		{"System-wide power settings:\n SleepDisabled\t\t1\n sleep 1", true},
		{" SleepDisabled 0\n sleep 0 (sleep prevented by powerd)", false},
		{" sleep 0\n Sleep On Power Button 1", false},
		{"", false},
	} {
		if parseSleepDisabled(tt.text) != tt.want {
			t.Errorf("wrong sleep setting for %q", tt.text)
		}
	}
	output := "SleepDisabled 1"
	a := makeAgent(t, false, func(_ context.Context, args ...string) ([]byte, error) {
		if !slices.Equal(args, []string{pmset, "-g"}) {
			t.Fatalf("unexpected power command %v", args)
		}
		return []byte(output), nil
	})
	command(t, a, `{"command":"suspend"}`, 501)
	command(t, a, `{"command":"suspend","mode":"immediate"}`, 501)
	if s := a.snapshot(); !s.SleepDisabled || s.Scheduled != "" || !s.Rejected || s.LastCommand != "suspend" || a.LastCommand() != nil {
		t.Fatal(s)
	}
	output = "sleep 0"
	command(t, a, `{"command":"suspend"}`, 200)
	if s := a.snapshot(); s.SleepDisabled || s.Scheduled != "suspend" || s.LastCommand != "suspend" || s.LastAt == 0 {
		t.Fatal(s)
	}
	output = "SleepDisabled 1"
	a.execute(t.Context(), "suspend", systemActions["suspend"])
	if s := a.snapshot(); !s.SleepDisabled || s.Failed != "suspend" {
		t.Fatal(s)
	}
}

func TestImmediateSleepAndLock(t *testing.T) {
	calls := make(chan []string, 4)
	a := makeAgent(t, true, func(_ context.Context, args ...string) ([]byte, error) {
		if slices.Equal(args, []string{pmset, "-g"}) {
			return []byte("sleep 0"), nil
		}
		calls <- args
		return nil, nil
	})
	expect := func(want ...string) {
		t.Helper()
		select {
		case got := <-calls:
			if !slices.Equal(got, want) {
				t.Fatal(got)
			}
		case <-time.After(time.Second):
			t.Fatal("no action")
		}
	}
	a.immediateSleep = true
	command(t, a, `{"command":"suspend","mode":"default"}`, 200)
	expect(pmset, "sleepnow")
	for _, body := range []string{`{"command":"suspend","mode":"grace"}`, `{"command":"suspend","minutes":10}`, `{"command":"shutdown"}`, `{"command":"restart"}`} {
		command(t, a, body, 200)
		if s := a.snapshot(); s.Scheduled == "" || s.At < time.Now().Add(290*time.Second).Unix() {
			t.Fatal(s)
		}
		a.timer.End("test", false)
	}
	command(t, a, `{"command":"lock"}`, 501)
	if s := a.snapshot(); !s.Rejected || s.LastCommand != "lock" {
		t.Fatal(s)
	}
	a.lockAllowed.Set(true)
	command(t, a, `{"command":"lock"}`, 200)
	expect(lockHelper(), "--lock-screen")
	if s := a.snapshot(); s.LastCommand != "lock" || s.Rejected {
		t.Fatal("missing lock receipt")
	}
}

func TestRestartRequiresPowerPermission(t *testing.T) {
	const body = `{"command":"restart","mode":"immediate"}`
	disabled := makeAgent(t, false, nil)
	command(t, disabled, body, 501)
	if s := disabled.snapshot(); !s.Rejected || s.LastCommand != "restart" || s.Scheduled != "" {
		t.Fatal(s)
	}

	// Check the exact system request without sending any Apple events.
	calls := make(chan []string, 1)
	enabled := makeAgent(t, true, func(_ context.Context, args ...string) ([]byte, error) {
		calls <- args
		return nil, nil
	})
	command(t, enabled, body, 200)
	select {
	case args := <-calls:
		if !slices.Equal(args, []string{osascript, "-e", `tell application "System Events" to restart`}) {
			t.Fatal(args)
		}
	case <-time.After(time.Second):
		t.Fatal("no restart request")
	}
	if s := enabled.snapshot(); s.Rejected || s.LastCommand != "restart" || s.Scheduled != "" {
		t.Fatal(s)
	}
}

func TestScreenCommand(t *testing.T) {
	called := make(chan string, 1)
	a := makeAgent(t, false, func(_ context.Context, args ...string) ([]byte, error) {
		called <- strings.Join(args, " ")
		return nil, nil
	})
	command(t, a, `{"command":"turnscreenoff"}`, 200)
	select {
	case cmd := <-called:
		if !strings.Contains(cmd, "displaysleepnow") {
			t.Fatal(cmd)
		}
	case <-time.After(time.Second):
		t.Fatal("screen action missing")
	}
}

func TestVolumeStepAndReadback(t *testing.T) {
	var scripts []string
	a := makeAgent(t, false, func(_ context.Context, args ...string) ([]byte, error) {
		scripts = append(scripts, args[len(args)-1])
		if len(scripts) == 1 {
			return []byte("95, true\n"), nil
		}
		return []byte("99, true\n"), nil
	})
	command(t, a, `{"command":"volume","value":101}`, 400)
	got := command(t, a, `{"command":"volumeup","value":15}`, 200)
	if len(scripts) != 3 || !strings.HasSuffix(scripts[1], " 100") || !strings.Contains(got, `"volume":99`) || !strings.Contains(got, `"muted":true`) {
		t.Fatalf("%v %s", scripts, got)
	}
}

func TestAwakeReleased(t *testing.T) {
	a := makeAgent(t, false, nil)
	a.awake.start = func() (*exec.Cmd, error) {
		c := exec.CommandContext(t.Context(), "/bin/sleep", "10")
		return c, c.Start()
	}
	t.Cleanup(func() { a.awake.TurnOff() })
	command(t, a, `{"command":"awake","value":1}`, 200)
	if !a.snapshot().Awake {
		t.Fatal("not held")
	}
	command(t, a, `{"command":"awakeoff"}`, 200)
	if a.snapshot().Awake {
		t.Fatal("still held")
	}
}

func TestBattery(t *testing.T) {
	for _, tt := range []struct {
		out      string
		pct      int
		charging bool
	}{
		{"Now drawing from 'AC Power'", -1, false},
		{" -InternalBattery-0 (id=123)  72%; discharging; 2:00 remaining", 72, false},
		{" -InternalBattery-0 (id=123)  43%; charging; 0:50 remaining", 43, true},
		{" -InternalBattery-0 (id=123)  80%; not charging; (no estimate)", 80, false},
	} {
		if b := parseBattery(tt.out); b.Percent != tt.pct || b.Present != (tt.pct >= 0) || b.Charging != tt.charging {
			t.Errorf("got %+v", b)
		}
	}
}

// Drive the same pipes as the SwiftUI app, including a scheduled command
// arriving over TCP, cancellation from the menu bar and exit on GUI close.
func TestAppLifecycle(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	input, writer := io.Pipe()
	defer writer.Close()
	reader, output := io.Pipe()
	defer reader.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	done := make(chan string, 1)
	go func() {
		defer output.Close()
		defer input.Close()
		done <- serve(ctx, input, output, func(string, string) (net.Listener, error) { return ln, nil },
			func(_ context.Context, args ...string) ([]byte, error) {
				if args[0] == pmset && args[1] == "-g" {
					return []byte("Now drawing from 'AC Power'"), nil
				}
				if args[0] == osascript && strings.HasPrefix(args[2], "set v to") {
					return []byte("42, false"), nil
				}
				t.Errorf("unexpected action %v", args)
				return nil, errors.ErrUnsupported
			})
	}()
	if err := json.NewEncoder(writer).Encode(settings{ID: testID, Secret: testSecret}); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bufio.NewReader(reader))
	check := func(want string) {
		t.Helper()
		var s snapshot
		if err := dec.Decode(&s); err != nil || s.Scheduled != want || s.Error != "" {
			t.Fatalf("snapshot %+v, %v", s, err)
		}
	}
	check("")
	post := func(path, body string) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "POST", "http://"+ln.Addr().String()+"/st/v1/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-PC-Secret", testSecret)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatal(resp.Status)
		}
	}
	post("command", `{"command":"suspend","minutes":15}`)
	check("suspend")

	// A subscribed hub should see local cancellation and a subsequent wake
	// without polling the Mac. Real multicast stays disabled in this test.
	events := make(chan string, 4)
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		var push struct {
			Type   string
			Status stapi.Status
		}
		if err != nil || json.Unmarshal(body, &push) != nil || strings.Contains(string(body), testSecret) ||
			r.Header.Get("X-PC-Secret") != "" || push.Status.MachineID != testID || push.Status.Platform != "darwin" {
			t.Error("invalid or sensitive push")
			return
		}
		if push.Type == "schedule.cancelled" || push.Type == "power.resumed" {
			if push.Status.Schedule["active"] != false {
				t.Error("push still shows cancelled timer")
			}
			events <- push.Type
		}
	}))
	defer hub.Close()
	post("subscribe", `{"callback":"`+hub.URL+`"}`)
	if _, err := io.WriteString(writer, "cancel\nwake\n"); err != nil {
		t.Fatal(err)
	}
	check("")
	for _, want := range []string{"schedule.cancelled", "power.resumed"} {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("push %q, want %q", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("missing push %q", want)
		}
	}
	writer.Close()
	select {
	case code := <-done:
		if code != "" {
			t.Fatal(code)
		}
	case <-ctx.Done():
		t.Fatal("agent did not stop")
	}
}

func TestDiscoveryRetry(t *testing.T) {
	start := time.Now()
	var retry discoveryRetry
	quiet := func() (map[string]string, error) { return nil, nil }
	retry.reset(start, nil)
	if retry.due(start, false, quiet) || !retry.due(start.Add(5*time.Second), false, quiet) {
		t.Fatal("silent initial sockets should be reopened after a short wait")
	}
	if retry.due(start.Add(6*time.Second), false, quiet) || retry.due(start.Add(time.Minute), true, quiet) {
		t.Fatal("reopened too soon or after traffic arrived")
	}
	for d := time.Minute; d <= 6*time.Minute; d += time.Minute {
		retry.due(start.Add(d), false, quiet)
	}
	if retry.due(start.Add(time.Hour), false, quiet) {
		t.Fatal("keeps cycling on a quiet LAN")
	}
}

func TestDiscoveryTracksNetworkAfterLogin(t *testing.T) {
	start := time.Now()
	var retry discoveryRetry
	retry.reset(start, []status.SSDPInterface{{Name: "en0", IP: "192.168.1.4"}})
	lan := map[string]string{"en0": "192.168.1.4"}
	both := map[string]string{"en0": "192.168.1.4", "en1": "192.168.1.10"}
	for _, step := range []struct {
		after time.Duration
		ips   map[string]string
		want  bool
	}{
		{10 * time.Second, lan, false},
		{20 * time.Second, both, true}, // Wi-Fi acquired an address
		{30 * time.Second, both, false},
		{40 * time.Second, nil, false}, // transient enumeration failure
		{50 * time.Second, both, false},
		{time.Minute, lan, true},
		{time.Hour, map[string]string{"en0": "192.168.1.5"}, true},
	} {
		scan := func() (map[string]string, error) {
			if step.ips == nil {
				return nil, errors.ErrUnsupported
			}
			return step.ips, nil
		}
		if got := retry.due(start.Add(step.after), true, scan); got != step.want {
			t.Errorf("at %s with traffic on en0: restart = %t, want %t", step.after, got, step.want)
		}
	}
}

func TestDiscoveryAddresses(t *testing.T) {
	wifi := status.SSDPInterface{Name: "en1", IP: "192.168.1.10"}
	wired := status.SSDPInterface{Name: "en0", IP: "192.168.1.4"}
	all := []status.SSDPInterface{wifi, {Name: "en7", IP: "169.254.1.1"}, wired}
	got := privateInterfaces(all)
	if !slices.Equal(got, []status.SSDPInterface{wifi, wired}) {
		t.Fatal(got)
	}
}
