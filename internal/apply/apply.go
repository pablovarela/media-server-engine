package apply

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pablovarela/media-server-engine/internal/paint"
	"github.com/pablovarela/media-server-engine/internal/report"
)

var (
	PullAttempts = 4
	PullRetry    = 30 * time.Second
)

type registryTrouble struct {
	signs          []string
	namesARegistry bool
	retryMessage   string
	gaveUp         error
}

var registryTroubles = []registryTrouble{
	{
		signs:        []string{"toomanyrequests", "Too Many Requests", "retry-after:"},
		retryMessage: "A registry is limiting requests", gaveUp: errors.New("a registry kept refusing pulls as too many requests; try again later"),
	},
	{
		signs:          []string{"context deadline exceeded", "i/o timeout", "TLS handshake timeout", "connection reset by peer", "timeout awaiting response headers"},
		namesARegistry: true,
		retryMessage:   "A registry isn't answering", gaveUp: errors.New("a registry kept timing out; try again later"),
	},
}

func troubleWith(err error) (registryTrouble, bool) {
	text := err.Error()
	for _, trouble := range registryTroubles {
		if trouble.namesARegistry && !strings.Contains(text, "https://") {
			continue
		}
		for _, sign := range trouble.signs {
			if strings.Contains(text, sign) {
				return trouble, true
			}
		}
	}
	return registryTrouble{}, false
}

type Stack interface {
	BindSources() []string
	Pull(ctx context.Context) (string, error)
	Up(ctx context.Context) (string, error)
	Reattach(ctx context.Context) (string, error)
}

type Checks interface {
	SetUp(ctx context.Context) (set, failures []string)
}

type Wiring interface {
	Wire(ctx context.Context) (string, error)
}

type Forwarding interface {
	Sync(ctx context.Context) (string, error)
}

type Page interface {
	Reload(ctx context.Context) error
}

type Images interface {
	Prune(ctx context.Context) error
}

type Timers interface {
	Set(ctx context.Context) (result string, warnings []string, err error)
}

type Apply struct {
	Stack       Stack
	Checks      Checks
	Wiring      Wiring
	Forwarding  Forwarding
	Page        Page
	Images      Images
	Timers      Timers
	KeepStopped string
	MkdirAll    func(path string) error
	Sleep       func(ctx context.Context, d time.Duration) error
	Report      *report.Reporter
}

func (a *Apply) Run(ctx context.Context) error {
	converged := a.converge(ctx)
	if ctx.Err() != nil {
		return converged
	}
	timers := a.setUpTimers(ctx)
	if converged != nil {
		return converged
	}
	return timers
}

func (a *Apply) converge(ctx context.Context) error {
	a.setUpChecks(ctx)
	if err := a.createDataFolders(); err != nil {
		return err
	}
	if err := a.pull(ctx); err != nil {
		return err
	}
	if a.KeepStopped != "" {
		a.Report.Say("Leaving the stack stopped: " + a.KeepStopped + ".")
		return nil
	}
	return a.startAndWire(ctx)
}

func (a *Apply) startAndWire(ctx context.Context) error {
	if err := a.start(ctx); err != nil {
		return err
	}
	wired := a.wire(ctx)
	a.forwardPort(ctx)
	if err := a.Page.Reload(ctx); err != nil && wired == nil {
		return err
	}
	if wired != nil {
		return wired
	}
	return a.Images.Prune(ctx)
}

func (a *Apply) forwardPort(ctx context.Context) {
	if a.Forwarding == nil {
		return
	}
	s := a.Report.Step("Forwarding the VPN port")
	result, err := a.Forwarding.Sync(ctx)
	if err != nil {
		s.Done("not now")
		a.Report.Warn(paint.Stderr.Warning("port forwarding: " + err.Error()))
		return
	}
	s.Done(result)
}

func (a *Apply) setUpTimers(ctx context.Context) error {
	if a.Timers == nil {
		return nil
	}
	s := a.Report.Step("Setting up the timers")
	result, warnings, err := a.Timers.Set(ctx)
	if err != nil {
		return s.Fail(err)
	}
	s.Done(result)
	for _, warning := range warnings {
		a.Report.Warn(paint.Stderr.Warning(warning))
	}
	return nil
}

func (a *Apply) step(title string, do func() (string, error)) error {
	s := a.Report.Step(title)
	result, err := do()
	if err != nil {
		return s.Fail(err)
	}
	s.Done(result)
	return nil
}

func (a *Apply) setUpChecks(ctx context.Context) {
	SetUpChecks(ctx, a.Checks, a.Report)
}

func SetUpChecks(ctx context.Context, checks Checks, r *report.Reporter) {
	if checks == nil {
		return
	}
	s := r.Step("Setting up the Healthchecks checks")
	set, failures := checks.SetUp(ctx)
	if len(set) > 0 {
		s.Done(strings.Join(set, ", "))
	} else {
		s.Done("none set up")
	}
	for _, failure := range failures {
		r.Warn(paint.Stderr.Warning("healthchecks: could not set up " + failure))
	}
}

func (a *Apply) createDataFolders() error {
	return a.step("Creating the data folders", func() (string, error) {
		for _, source := range a.Stack.BindSources() {
			if err := a.MkdirAll(source); err != nil {
				return "", err
			}
		}
		return "done", nil
	})
}

func (a *Apply) pull(ctx context.Context) error {
	return a.step("Pulling images", func() (string, error) {
		for attempt := 1; ; attempt++ {
			result, err := a.Stack.Pull(ctx)
			if err == nil {
				return result, nil
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			trouble, retryable := troubleWith(err)
			if !retryable {
				return "", err
			}
			if attempt == PullAttempts {
				return "", trouble.gaveUp
			}
			wait := PullRetry * time.Duration(attempt)
			a.Report.Say(fmt.Sprintf("%s; trying the pull again in %s...", trouble.retryMessage, wait))
			if err := a.Sleep(ctx, wait); err != nil {
				return "", err
			}
		}
	})
}

func (a *Apply) start(ctx context.Context) error {
	started := a.step("Starting the stack", func() (string, error) { return a.Stack.Up(ctx) })
	reattached := a.step("Reattaching to gluetun", func() (string, error) { return a.Stack.Reattach(ctx) })
	if started != nil {
		return started
	}
	return reattached
}

func (a *Apply) wire(ctx context.Context) error {
	if a.Wiring == nil {
		return nil
	}
	s := a.Report.Step("Wiring the apps")
	result, err := a.Wiring.Wire(ctx)
	if err != nil {
		return s.FailWithoutTail(err)
	}
	s.Done(result)
	return nil
}
