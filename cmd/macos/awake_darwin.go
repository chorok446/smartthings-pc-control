package main

import (
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/Protomothis/smartthings-pc-control/service/core"
	"github.com/Protomothis/smartthings-pc-control/service/status"
)

// -i inhibits only idle sleep. -w prevents a leftover assertion if the
// agent crashes. The agent tracks the deadline across a manual sleep.
func inhibitIdle() (*exec.Cmd, error) {
	cmd := exec.Command(caffeinate, "-i", "-w", strconv.Itoa(os.Getpid()))
	return cmd, cmd.Start()
}

type keepAwake struct {
	bus   *core.Notifier
	start func() (*exec.Cmd, error)
	mu    sync.Mutex
	cmd   *exec.Cmd
	until time.Time
}

func (k *keepAwake) View() status.AwakeView {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.until.IsZero() && !time.Now().Before(k.until) {
		k.release()
	}
	return status.AwakeView{On: k.cmd != nil, Until: k.until}
}

func (k *keepAwake) TurnOn(minutes int) (status.AwakeView, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cmd == nil {
		cmd, err := k.start()
		if err != nil {
			return status.AwakeView{}, err
		}
		k.cmd = cmd
		go func() {
			_ = cmd.Wait()
			k.mu.Lock()
			defer k.mu.Unlock()
			if k.cmd == cmd {
				k.clear()
			}
		}()
	}
	k.until = time.Time{}
	if minutes > 0 {
		k.until = time.Now().Round(0).Add(time.Duration(minutes) * time.Minute)
	}
	v := status.AwakeView{On: true, Until: k.until}
	k.bus.EmitDevice("awake", "changed", map[string]string{"on": "true", "until": v.Wire().Until})
	return v, nil
}

func (k *keepAwake) TurnOff() (status.AwakeView, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	wasOn := k.cmd != nil
	err := k.release()
	return status.AwakeView{On: k.cmd != nil, Until: k.until}, wasOn, err
}

func (k *keepAwake) release() error {
	if k.cmd == nil {
		return nil
	}
	if err := k.cmd.Process.Kill(); err != nil && err != os.ErrProcessDone {
		return err
	}
	k.clear()
	return nil
}

func (k *keepAwake) clear() {
	k.cmd, k.until = nil, time.Time{}
	k.bus.EmitDevice("awake", "changed", map[string]string{"on": "false", "until": ""})
}
