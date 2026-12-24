package oneapp

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneplatform/shell"
)

// Notification is a message for the desktop's notification area.
type Notification struct {
	// ID names it; showing one with the ID of one still up replaces it. An
	// empty ID is given one.
	ID          string
	Title, Body string
	// Buttons are offered where the desktop has them.
	Buttons []NotificationAction
	// OnClick runs when the person clicks the notification itself.
	OnClick func()
	// HideInFront keeps the notification out of sight while the app is the
	// one in front, on macOS. Linux and Windows ignore it.
	HideInFront bool
}

// NotificationAction is a button on a notification.
type NotificationAction struct {
	// ID is what [App.OnNotificationActivated] reports. It is unique among
	// the notification's buttons and is not "default", which names the
	// notification itself; an empty one is given "button0", "button1" and so
	// on by position.
	ID    string
	Label string
	// OnClick runs when the person clicks the button.
	OnClick func()
}

// maxNotices bounds the notifications whose callbacks are kept.
const maxNotices = 256

type notices struct {
	mu        sync.Mutex // guards all but subs and queue, which the UI goroutine owns
	listening bool
	shown     map[string]Notification
	order     []string
	subs      listen.List[func(id, action string)]
	next      atomic.Uint64 // of the IDs given to notifications without one
	last      string        // the click reported last, and when; the UI goroutine's
	lastAt    time.Time
	queue     serial // keeps showing and closing in the order asked
}

// Notify shows a notification; its callbacks run on the UI goroutine. The
// system may first ask the person for permission, so the answer comes to done,
// which may be nil. Where notifications are switched off the error matches
// [shell.ErrUnavailable].
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) Notify(n Notification, done func(error)) {
	if n.ID == "" {
		n.ID = "oneapp-" + strconv.FormatUint(a.notices.next.Add(1), 10)
	}
	n.Buttons = slices.Clone(n.Buttons)
	if err := nameButtons(n.Buttons); err != nil {
		if done != nil {
			done(err)
		}
		return
	}
	show := func(ctx context.Context) (struct{}, error) { return struct{}{}, a.notify(ctx, n) }
	laterErr(a, a.standShell != nil, errorOnly(inOrder(&a.notices.queue, show)), done)
}

// nameButtons gives the buttons without an ID one, and refuses IDs that would
// not tell the choices apart.
func nameButtons(buttons []NotificationAction) error {
	taken := map[string]bool{"default": true}
	for i := range buttons {
		b := &buttons[i]
		if b.ID == "" {
			b.ID = "button" + strconv.Itoa(i)
		}
		if taken[b.ID] {
			return fmt.Errorf("oneapp: notification button %q: the ID %q is taken", b.Label, b.ID)
		}
		taken[b.ID] = true
	}
	return nil
}

func (a *App) notify(ctx context.Context, n Notification) error {
	d, err := a.desktopShell(ctx)
	if err != nil {
		return err
	}
	s := &a.notices
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.listening {
		// Asked first, so that a session without a service is an error here.
		if _, err := d.NotificationBackend(context.Background()); err != nil {
			return err
		}
		events := d.NotificationEvents()
		s.listening, s.shown = true, map[string]Notification{}
		go func() {
			for e := range events {
				a.Post(func() { a.noticed(e) })
			}
		}()
	}
	msg := shell.Notification{ID: n.ID, Title: n.Title, Body: n.Body, DefaultAction: "default", HideInFront: n.HideInFront}
	for _, b := range n.Buttons {
		msg.Actions = append(msg.Actions, shell.NotificationAction{ID: b.ID, Label: b.Label})
	}
	if err := d.Notify(ctx, msg); err != nil {
		return err
	}
	if _, ok := s.shown[n.ID]; !ok {
		if len(s.order) >= maxNotices {
			delete(s.shown, s.order[0])
			s.order = s.order[1:]
		}
		s.order = append(s.order, n.ID)
	}
	s.shown[n.ID] = n
	return nil
}

// CloseNotification takes a notification off the screen; closing one that is
// not showing is not an error. done may be nil.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) CloseNotification(id string, done func(error)) {
	close := func(ctx context.Context) (struct{}, error) {
		d, err := a.desktopShell(ctx)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, d.CloseNotification(ctx, id)
	}
	laterErr(a, a.standShell != nil, errorOnly(inOrder(&a.notices.queue, close)), done)
}

// OnNotificationActivated registers fn to run when the person clicks a
// notification of this app or one of its buttons, after that notification's
// own function. action is "default" or the button's ID.
// The returned function removes it.
func (a *App) OnNotificationActivated(fn func(id, action string)) (remove func()) {
	return a.notices.subs.Add(fn)
}

// toastRepeat is how soon the same click reported by the other of Windows'
// two routes is taken as that click again.
const toastRepeat = 5 * time.Second

// deliverToast reports the click on a notification that Windows hands a
// packaged program as an argument: it starts the program again with it, even
// while a copy runs.
func (a *App) deliverToast(args []string) {
	if t, ok := shell.ParseToastActivation(args); ok {
		a.noticed(shell.NotificationEvent{ID: t.ID, Action: t.Action})
	}
}

func (a *App) noticed(e shell.NotificationEvent) {
	if e.Closed {
		return
	}
	if onWindows() {
		click := e.ID + "\x00" + e.Action
		if click == a.notices.last && time.Since(a.notices.lastAt) < toastRepeat {
			a.notices.last = ""
			return
		}
		a.notices.last, a.notices.lastAt = click, time.Now()
	}
	a.notices.mu.Lock()
	n, ok := a.notices.shown[e.ID]
	a.notices.mu.Unlock()
	if ok {
		fn := n.OnClick
		for _, b := range n.Buttons {
			if e.Action == b.ID {
				fn = b.OnClick
			}
		}
		if fn != nil {
			a.guard(FaultEventHandler, fn)
		}
	}
	for fn := range a.notices.subs.All() {
		a.guard(FaultEventHandler, func() { fn(e.ID, e.Action) })
	}
}
