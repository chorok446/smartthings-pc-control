package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Protomothis/smartthings-pc-control/service/action"
	"github.com/Protomothis/smartthings-pc-control/service/core"
	"github.com/Protomothis/smartthings-pc-control/service/devstate"
	"github.com/Protomothis/smartthings-pc-control/service/session"
	"github.com/Protomothis/smartthings-pc-control/service/status"
	"github.com/Protomothis/smartthings-pc-control/useraction"
)

type sound struct {
	run    runner
	bus    *core.Notifier
	mu     sync.Mutex // serialize read-modify-write, including background samples
	sample devstate.Sample[useraction.Audio]
}

func (s *sound) read(ctx context.Context) (useraction.Audio, error) {
	out, err := s.run(ctx, osascript, "-e", "set v to get volume settings", "-e", "return {output volume of v, output muted of v}")
	if err != nil {
		return useraction.Audio{}, err
	}
	level, mute, _ := strings.Cut(strings.TrimSpace(string(out)), ", ")
	volume, err := strconv.Atoi(level)
	if err != nil || volume < 0 || volume > 100 || (mute != "true" && mute != "false") {
		return useraction.Audio{}, &session.ActionError{Code: useraction.CodeUnsupported, Message: "volume control unavailable"}
	}
	return useraction.Audio{Volume: volume, Muted: mute == "true"}, nil
}

func (s *sound) update(ctx context.Context) (useraction.Audio, error) {
	v, err := s.read(ctx)
	if err == nil {
		if _, changed := s.sample.Note(v, time.Now()); changed {
			s.bus.EmitDevice("audio", "changed", nil)
		}
	}
	return v, err
}

func (s *sound) refresh(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.update(ctx)
}

func (s *sound) Run(ctx context.Context, name string, value *int) (session.Result, error) {
	if !action.IsAudio(name) {
		return session.Result{}, errors.ErrUnsupported
	}
	args, err := action.MediaArgs(name, value)
	if err != nil {
		return session.Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	var script string
	switch args[1] {
	case "mute":
		script = "set volume with output muted"
		if args[2] == "off" {
			script = "set volume without output muted"
		}
	case "step", "set":
		// MediaArgs has already checked the range and formatted an integer.
		n, err := strconv.Atoi(args[2])
		if err != nil {
			return session.Result{}, err
		}
		if args[1] == "step" {
			before, err := s.read(ctx)
			if err != nil {
				return session.Result{}, err
			}
			n = min(100, max(0, before.Volume+n))
		}
		script = "set volume output volume " + strconv.Itoa(n)
	default:
		return session.Result{}, errors.ErrUnsupported
	}
	if _, err := s.run(ctx, osascript, "-e", script); err != nil {
		return session.Result{}, err
	}
	v, err := s.update(ctx)
	if err != nil {
		return session.Result{}, err
	}
	return session.Result{OK: true, Audio: &v}, nil
}

func (s *sound) view() status.Audio {
	v, at, ok := s.sample.Fresh(time.Now(), time.Minute)
	if !ok {
		return status.Audio{}
	}
	return audioView(v, at)
}

func (s *sound) AudioView(v useraction.Audio) status.Audio { return audioView(v, time.Now()) }
func audioView(v useraction.Audio, at time.Time) status.Audio {
	return status.Audio{Available: true, Volume: &v.Volume, Muted: &v.Muted, UpdatedAt: at.Format(time.RFC3339)}
}
