package native

import (
	"math"
	"slices"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// eventOf converts a page event into the protocol's event for the node whose
// listener is running.
func (d *Document) eventOf(id changeset.NodeID, e *onerender.Event) *changeset.Event {
	ev := &changeset.Event{
		Type: e.Type, Target: d.NodeOf(e.Target), CurrentTarget: id, RelatedTarget: d.NodeOf(e.RelatedTarget),
		ClientX: e.ClientX, ClientY: e.ClientY, Button: e.Button, Buttons: e.Buttons,
		PageX: e.PageX, PageY: e.PageY, ScreenX: e.ScreenX, ScreenY: e.ScreenY, Detail: e.Detail,
		DeltaX: e.DeltaX, DeltaY: e.DeltaY, DeltaMode: changeset.DeltaMode(e.DeltaMode),
		Key: e.Key, Code: e.Code, Repeat: e.Repeat, Location: changeset.KeyLocation(e.Location), IsComposing: e.IsComposing,
		InputType: e.InputType, Data: e.Data,
		PointerID: e.PointerID, PointerType: e.PointerType, IsPrimary: e.IsPrimary,
		Width: e.Width, Height: e.Height, Pressure: e.Pressure, TangentialPressure: e.TangentialPressure,
		TiltX: float64(e.TiltX), TiltY: float64(e.TiltY), Twist: float64(e.Twist),
		AltitudeAngle: e.AltitudeAngle, AzimuthAngle: e.AzimuthAngle,
		Modifiers: protoModifiers(e.Modifiers), DataTransfer: d.protoTransfer(e.DataTransfer),
	}
	if len(e.Touches)+len(e.TargetTouches)+len(e.ChangedTouches) > 0 {
		ev.TouchLists = &changeset.TouchLists{Touches: d.protoTouches(e.Touches),
			TargetTouches: d.protoTouches(e.TargetTouches), ChangedTouches: d.protoTouches(e.ChangedTouches)}
	}
	switch e.Type {
	case "resize":
		if id == changeset.WindowNode {
			ev.InnerWidth, ev.InnerHeight = d.page.Viewport()
		}
	case "visibilitychange":
		ev.Hidden = e.Data == "hidden"
		ev.Value = e.Data
	case "input", "change":
		if st, ok := d.page.State(e.Target); ok {
			ev.Value, ev.Checked = st.Value, st.Checked
		}
	default:
		ev.Value = e.Data // custom events carry their data here
	}
	return ev
}

func (d *Document) protoTouches(in []onerender.Touch) []changeset.TouchPoint {
	out := make([]changeset.TouchPoint, len(in))
	for i, t := range in {
		out[i] = changeset.TouchPoint{Identifier: t.ID, Target: d.NodeOf(t.Target),
			ClientX: t.ClientX, ClientY: t.ClientY, PageX: t.PageX, PageY: t.PageY,
			RadiusX: t.RadiusX, RadiusY: t.RadiusY, RotationAngle: t.RotationAngle, Force: t.Force}
		if math.IsNaN(out[i].Force) {
			out[i].Force = 0
		}
	}
	return out
}

// The names of the effects of a drag (HTML, DataTransfer.effectAllowed), in
// the order of their bits.
var effectNames = [...]string{"none", "copy", "move", "copyMove", "link", "copyLink", "linkMove", "all"}

func effects(name string) changeset.DragEffects {
	if i := slices.Index(effectNames[:], name); i >= 0 {
		return changeset.DragEffects(i)
	}
	return changeset.DragAll // "uninitialized"
}

func effectName(e changeset.DragEffects) string { return effectNames[e&changeset.DragAll] }

// protoTransfer copies a page's data store for one listener.
func (d *Document) protoTransfer(in *onerender.DataTransfer) *changeset.DataTransfer {
	if in == nil {
		return nil
	}
	out := changeset.NewDataTransfer()
	out.EffectAllowed = effects(in.EffectAllowed())
	if in.DropEffect() != "none" {
		out.DropEffect = effects(in.DropEffect())
	}
	hasFiles := false
	for _, t := range in.Types() {
		if t == "Files" {
			hasFiles = true
			continue
		}
		out.SetData(t, in.Data(t))
	}
	for i, f := range in.Files() {
		file := &changeset.DataTransferFile{Name: f.Name, MIMEType: f.Type, Size: f.Size, Content: f.Reader}
		if i < len(d.dropped) {
			file.Path = d.dropped[i]
		}
		out.Files = append(out.Files, file)
	}
	// A drag shows that it carries files before it lets them be read: one
	// empty entry keeps "Files" among the types.
	if hasFiles && len(out.Files) == 0 {
		out.Files = []*changeset.DataTransferFile{{}}
	}
	return out
}

// writeTransfer hands what a listener did to its copy back to the page's
// store, which ignores it where the store may not be written.
func writeTransfer(to *onerender.DataTransfer, from *changeset.DataTransfer) {
	if to == nil || from == nil {
		return
	}
	types := func(all []string) []string {
		return slices.DeleteFunc(all, func(t string) bool { return t == "Files" })
	}
	before, after := types(to.Types()), types(from.Types())
	if !slices.Equal(before, after) || slices.ContainsFunc(after, func(t string) bool { return to.Data(t) != from.Data(t) }) {
		to.ClearData()
		for _, t := range after {
			to.SetData(t, from.Data(t))
		}
	}
	if from.EffectAllowed != effects(to.EffectAllowed()) {
		to.SetEffectAllowed(effectName(from.EffectAllowed))
	}
	if from.DropEffect != 0 {
		to.SetDropEffect(effectName(from.DropEffect))
	}
}

// settle carries what a listener did with its copy of an event back to the
// page's event.
func settle(e *onerender.Event, ev *changeset.Event) {
	writeTransfer(e.DataTransfer, ev.DataTransfer)
	if ev.PropagationStopped() {
		e.StopPropagation()
	}
	if ev.DefaultPrevented() {
		e.PreventDefault()
	}
}
