package oneapp

// The harness's view of the stand-in desktop an app with simulated services
// opens in place of the system's (see [WithDesktopServices]).

import (
	"errors"
	"slices"
	"strconv"

	"recursiveai.org/go/oneplatform/shell"
)

func (a *App) standDialogs() []shell.PendingDialog {
	if a.standShell == nil {
		return nil
	}
	return a.standShell.Dialogs()
}

// answerStandDialog accepts the stand-in's dialog at index with paths, or
// cancels it when paths is nil.
func (a *App) answerStandDialog(index int, paths []string) error {
	var err error
	if paths == nil {
		err = a.standShell.CancelDialog(index)
	} else {
		err = a.standShell.AnswerDialog(index, paths...)
	}
	switch {
	case errors.Is(err, shell.ErrNoDialog):
		return vErr(codeNoMatch, "no such dialog")
	case errors.Is(err, shell.ErrBadAnswer):
		return vErr(codeInvalid, "%v", err)
	}
	return err
}

// standOpened are the targets the stand-in was asked to open with one of the
// actions.
func (a *App) standOpened(actions ...string) []shell.Opening {
	if a.standShell == nil {
		return nil
	}
	return slices.DeleteFunc(a.standShell.Opened(), func(o shell.Opening) bool { return !slices.Contains(actions, o.Action) })
}

// notificationsVerb lists, clicks and closes the notifications of a stand-in
// desktop.
func notificationsVerb() *verb {
	return &verb{name: "notifications", doc: "A headless app's notifications: list them, click one or one of its buttons, or close it.",
		args: []argSpec{{"action", kString, "list (default), click or close"}, {"id", kString, "which one (default the newest)"}, {"button", kString, "a button's index or label"}},
		run: func(c *call) (any, error) {
			s := c.app.standShell
			if s == nil {
				return nil, vErr(codeUnavailable, "notifications lists a stand-in desktop's; the system shows its own")
			}
			action, err := c.str("action", "list")
			if err != nil {
				return nil, err
			}
			all := s.Notifications()
			if action == "list" {
				list := []map[string]any{}
				for _, n := range all {
					buttons := []string{}
					for _, b := range n.Actions {
						buttons = append(buttons, b.Label)
					}
					list = append(list, map[string]any{"id": n.ID, "title": n.Title, "body": n.Body, "icon": n.Icon, "clickable": n.DefaultAction != "", "buttons": buttons})
				}
				return map[string]any{"notifications": list}, nil
			}
			if action != "click" && action != "close" {
				return nil, vErr(codeInvalid, "action must be list, click or close")
			}
			id, err := c.str("id", "")
			if err != nil {
				return nil, err
			}
			i := len(all) - 1
			if id != "" {
				i = slices.IndexFunc(all, func(n shell.Notification) bool { return n.ID == id })
			}
			if i < 0 {
				return nil, vErr(codeNoMatch, "no such notification")
			}
			n := all[i]
			if action == "close" {
				s.DismissNotification(n.ID)
				return map[string]any{}, nil
			}
			pressed := ""
			if c.has("button") {
				button, err := c.str("button", "")
				if err != nil {
					return nil, err
				}
				at := slices.IndexFunc(n.Actions, func(b shell.NotificationAction) bool { return b.Label == button })
				if j, err := strconv.Atoi(button); at < 0 && err == nil {
					at = j
				}
				if at < 0 || at >= len(n.Actions) {
					return nil, vErr(codeNoMatch, "the notification has no button %q", button)
				}
				pressed = n.Actions[at].ID
			}
			s.ClickNotification(n.ID, pressed)
			return map[string]any{}, nil
		}}
}
