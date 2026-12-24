package oneapp

import (
	"context"
	"errors"
	"fmt"

	"recursiveai.org/go/oneplatform/permission"
)

// Permission is something a system may ask the person about before an app
// gets it.
type Permission string

// The permissions.
const (
	PermissionCamera        Permission = "camera"
	PermissionMicrophone    Permission = "microphone"
	PermissionNotifications Permission = "notifications"
	PermissionLocation      Permission = "location"
)

// PermissionStatus is the person's answer so far.
type PermissionStatus string

// The answers. A desktop that has no such question answers
// PermissionUnavailable.
const (
	PermissionGranted       PermissionStatus = "granted"
	PermissionNotDetermined PermissionStatus = "not_determined"
	PermissionDenied        PermissionStatus = "denied"
	PermissionRestricted    PermissionStatus = "restricted"
	PermissionUnavailable   PermissionStatus = "unavailable"
)

// PermissionStatus returns where the person's answer for p stands, without
// asking: macOS asks as a phone does, Windows reports the privacy switches of
// Settings, and Linux outside a sandbox has no such consent, so everything is
// granted. PermissionUnavailable means the system has no such question, or a
// program packaged this way cannot put it (see
// recursiveai.org/go/oneplatform/permission). A macOS bundle must say why it
// uses the camera, the microphone or the position: cameraUsage,
// microphoneUsage and locationUsage in oneapp.json.
func (a *App) PermissionStatus(p Permission) (PermissionStatus, error) {
	kind, ok := permissionKinds[p]
	if !ok {
		return "", fmt.Errorf("%w: permission %q", ErrOutOfRange, p)
	}
	if a.simulatedServices() {
		if s, ok := a.standIn.permissions[p]; ok {
			return s, nil
		}
		return PermissionNotDetermined, nil
	}
	return permissionAnswer(permission.Check(a.life, kind))
}

// RequestPermission asks the person for p where that has not been done and
// calls done on the UI goroutine with where it then stands. A refusal is a
// status, not an error, and the system asks only once. A headless app answers
// as [App.PermissionStatus] does.
//
// Call it on the UI goroutine; done is not called if the app ends first.
func (a *App) RequestPermission(p Permission, done func(PermissionStatus, error)) {
	kind, ok := permissionKinds[p]
	if !ok || a.simulatedServices() {
		s, err := a.PermissionStatus(p)
		if done != nil {
			done(s, err)
		}
		return
	}
	request := func(ctx context.Context) (PermissionStatus, error) {
		return permissionAnswer(permission.Request(ctx, kind))
	}
	later(a, false, request, done)
}

var permissionKinds = map[Permission]permission.Kind{
	PermissionCamera:        permission.Camera,
	PermissionMicrophone:    permission.Microphone,
	PermissionNotifications: permission.Notifications,
	PermissionLocation:      permission.Location,
}

// permissionAnswer spells a system's answer as this package does.
func permissionAnswer(s permission.Status, err error) (PermissionStatus, error) {
	switch {
	case errors.Is(err, permission.ErrUnavailable):
		return PermissionUnavailable, nil
	case err != nil:
		return "", fmt.Errorf("oneapp: %w", err)
	}
	switch s {
	case permission.Granted:
		return PermissionGranted, nil
	case permission.Denied:
		return PermissionDenied, nil
	case permission.Restricted:
		return PermissionRestricted, nil
	}
	return PermissionNotDetermined, nil
}

func permissionVerb() *verb {
	return &verb{name: "permission", doc: "Reads, or scripts, what an app on stand-ins is answered for a permission.",
		args: []argSpec{{"permission", kString, "camera, microphone, notifications or location"}, {"status", kString, "granted, not_determined, denied, restricted or unavailable"}},
		run: func(c *call) (any, error) {
			name, err := c.str("permission", "")
			if err != nil {
				return nil, err
			}
			p := Permission(name)
			if _, err := c.app.PermissionStatus(p); err != nil {
				return nil, vErr(codeInvalid, "%v", err)
			}
			if c.has("status") {
				s, err := c.str("status", "")
				if err != nil {
					return nil, err
				}
				switch v := PermissionStatus(s); v {
				case PermissionGranted, PermissionNotDetermined, PermissionDenied, PermissionRestricted, PermissionUnavailable:
					if !c.app.simulatedServices() {
						return nil, vErr(codeUnavailable, "the harness does not change a real desktop's answers")
					}
					if c.app.standIn.permissions == nil {
						c.app.standIn.permissions = map[Permission]PermissionStatus{}
					}
					c.app.standIn.permissions[p] = v
				default:
					return nil, vErr(codeInvalid, "unknown status %q", s)
				}
			}
			s := PermissionUnavailable // a real desktop is not asked by a test
			if c.app.simulatedServices() {
				s, _ = c.app.PermissionStatus(p)
			}
			return map[string]any{"permission": name, "status": string(s)}, nil
		}}
}
