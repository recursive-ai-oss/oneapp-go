package oneapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneplatform/power"
	"recursiveai.org/go/oneplatform/secret"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/oneplatform/speech"
)

// services are the system services an app opens on first use.
type services struct {
	mu sync.Mutex

	memory map[[2]string][]byte // a headless app's secret store

	power       *power.Monitor
	onPower     listen.List[func(power.Event)]
	powerLog    []power.Event
	release     func() error
	hold        string
	speech      *speech.Synth
	onSpeech    listen.List[func(speech.Event)]
	speechTrace []speech.Event
}

const maxTrace = 4096

// ---- secrets ----

// ErrNoSecret is matched by Secret when nothing is stored under the name.
var ErrNoSecret = errors.New("oneapp: no such secret")

// secretNames refuses the names no store can hold.
func secretNames(service, account string) error {
	for _, s := range []string{service, account} {
		if s == "" || strings.ContainsRune(s, 0) {
			return fmt.Errorf("%w: a secret's service and account are not empty and hold no NUL", ErrOutOfRange)
		}
	}
	return nil
}

// secrets opens the system's secret store. An app on stand-ins keeps secrets
// in memory instead and reports memory true. A system without a store is an
// error matching shell.ErrUnavailable.
func (a *App) secrets(ctx context.Context) (c secret.Vault, memory bool, err error) {
	if a.simulatedServices() {
		return nil, true, nil
	}
	c, err = secret.OpenVault(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("oneapp: secret store: %w: %w", shell.ErrUnavailable, err)
	}
	return c, false, nil
}

// secretError marks a store that turned out not to be there.
func secretError(err error) error {
	if errors.Is(err, secret.ErrUnavailable) {
		return fmt.Errorf("oneapp: secret store: %w: %w", shell.ErrUnavailable, err)
	}
	return err
}

// SecretsAvailable tells done whether the system has a secret store to use.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) SecretsAvailable(done func(bool)) {
	var then func(bool, error)
	if done != nil {
		then = func(ok bool, _ error) { done(ok) }
	}
	later(a, a.simulatedServices(), func(ctx context.Context) (bool, error) {
		c, memory, err := a.secrets(ctx)
		if c != nil {
			c.Close()
		}
		return memory || err == nil, nil
	}, then)
}

// SaveSecret stores value under service and account in the system's secret
// store, replacing any earlier one. The store may ask the person to unlock it,
// so the answer comes to done, which may be nil. A headless app keeps it in
// memory. Calls about secrets take effect in the order made.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) SaveSecret(service, account string, value []byte, done func(error)) {
	value = append([]byte(nil), value...)
	save := func(ctx context.Context) (struct{}, error) {
		return struct{}{}, a.saveSecret(ctx, service, account, value)
	}
	laterErr(a, a.simulatedServices(), errorOnly(inOrder(&a.secretOrder, save)), done)
}

func (a *App) saveSecret(ctx context.Context, service, account string, value []byte) error {
	if err := secretNames(service, account); err != nil {
		return err
	}
	c, memory, err := a.secrets(ctx)
	if err != nil {
		return err
	}
	if memory {
		s := &a.ext.services
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.memory == nil {
			s.memory = map[[2]string][]byte{}
		}
		s.memory[[2]string{service, account}] = append([]byte(nil), value...)
		return nil
	}
	defer c.Close()
	return secretError(c.Set(ctx, service, account, value))
}

// Secret reads what SaveSecret stored and hands it to done; where nothing is
// stored the error is ErrNoSecret.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) Secret(service, account string, done func(value []byte, err error)) {
	read := func(ctx context.Context) ([]byte, error) { return a.readSecret(ctx, service, account) }
	later(a, a.simulatedServices(), inOrder(&a.secretOrder, read), done)
}

func (a *App) readSecret(ctx context.Context, service, account string) ([]byte, error) {
	if err := secretNames(service, account); err != nil {
		return nil, err
	}
	c, memory, err := a.secrets(ctx)
	if err != nil {
		return nil, err
	}
	if memory {
		s := &a.ext.services
		s.mu.Lock()
		defer s.mu.Unlock()
		v, ok := s.memory[[2]string{service, account}]
		if !ok {
			return nil, ErrNoSecret
		}
		return append([]byte(nil), v...), nil
	}
	defer c.Close()
	v, err := c.Get(ctx, service, account)
	if errors.Is(err, secret.ErrNotFound) {
		return nil, ErrNoSecret
	}
	if err != nil {
		return nil, secretError(err)
	}
	return v, nil
}

// DeleteSecret removes a secret and tells done whether there was one.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) DeleteSecret(service, account string, done func(had bool, err error)) {
	remove := func(ctx context.Context) (bool, error) { return a.deleteSecret(ctx, service, account) }
	later(a, a.simulatedServices(), inOrder(&a.secretOrder, remove), done)
}

func (a *App) deleteSecret(ctx context.Context, service, account string) (bool, error) {
	if err := secretNames(service, account); err != nil {
		return false, err
	}
	c, memory, err := a.secrets(ctx)
	if err != nil {
		return false, err
	}
	if memory {
		s := &a.ext.services
		s.mu.Lock()
		defer s.mu.Unlock()
		_, ok := s.memory[[2]string{service, account}]
		delete(s.memory, [2]string{service, account})
		return ok, nil
	}
	defer c.Close()
	had, err := c.Delete(ctx, service, account)
	return had, secretError(err)
}

// ---- power ----

// Power returns the monitor of the machine's sleep, lock, idle and power
// source, watching the system from the first call. A headless app's monitor
// watches nothing: Report feeds it.
func (a *App) Power() *power.Monitor {
	s := &a.ext.services
	if s.power != nil {
		return s.power
	}
	handle := func(e power.Event) {
		a.Post(func() {
			if len(s.powerLog) < maxTrace {
				s.powerLog = append(s.powerLog, e)
			}
			for f := range s.onPower.All() {
				f(e)
			}
		})
	}
	if !a.cfg.Headless {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if m, err := power.Watch(ctx, handle); err == nil {
			s.power = m
			return m
		}
	}
	s.power = power.Simulated(handle)
	return s.power
}

// OnPower registers fn to run on the UI goroutine for every change the power
// monitor reports.
// The returned function removes it.
func (a *App) OnPower(fn func(power.Event)) (remove func()) {
	a.Power()
	return a.ext.services.onPower.Add(fn)
}

// ---- speech ----

// Speech returns the app's speech synthesizer. Its events reach OnSpeech.
func (a *App) Speech() *speech.Synth {
	s := &a.ext.services
	if s.speech == nil {
		s.speech = speech.New(func(e speech.Event) {
			a.Post(func() {
				if len(s.speechTrace) < maxTrace {
					s.speechTrace = append(s.speechTrace, e)
				}
				for f := range s.onSpeech.All() {
					f(e)
				}
			})
		})
	}
	return s.speech
}

// OnSpeech registers fn to run on the UI goroutine for every utterance event.
// The returned function removes it.
func (a *App) OnSpeech(fn func(speech.Event)) (remove func()) {
	return a.ext.services.onSpeech.Add(fn)
}

// ---- the device ----

// Capture takes a photograph or records a video with the device's camera
// application, which is for the phone builds: desktop systems have none to
// ask, and done, which may be nil, gets a [*DeviceError].
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) Capture(_ host.CaptureOptions, done func(host.File, error)) {
	if done != nil {
		done(host.File{}, &DeviceError{Service: "camera"})
	}
}

// closeServices releases what the services opened.
func (a *App) closeServices() {
	s := &a.ext.services
	if s.speech != nil {
		s.speech.Close()
	}
	if s.release != nil {
		s.release()
		s.release = nil
	}
	if s.power != nil {
		s.power.Close()
	}
}
