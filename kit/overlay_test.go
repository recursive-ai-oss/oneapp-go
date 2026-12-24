package kit

import "testing"

func TestResolve(t *testing.T) {
	view := box{0, 0, 480, 360}
	cases := []struct {
		name   string
		anchor box
		w, h   float64
		side   Side
		align  Align
		want   placement
	}{
		{"below start", box{100, 50, 80, 32}, 288, 100, SideBottom, AlignStart, placement{SideBottom, 100, 86}},
		{"shifts into the window", box{250, 50, 80, 32}, 288, 100, SideBottom, AlignStart, placement{SideBottom, 187, 86}},
		{"flips above at the bottom edge", box{100, 300, 80, 32}, 288, 100, SideBottom, AlignStart, placement{SideTop, 100, 196}},
		{"keeps the side when the other has less room", box{100, 150, 80, 32}, 288, 300, SideBottom, AlignStart, placement{SideBottom, 100, 186}},
		{"tooltip above centred", box{100, 100, 100, 32}, 100, 28, SideTop, AlignCenter, placement{SideTop, 100, 68}},
		{"tooltip flips below at the top edge", box{100, 0, 40, 8}, 100, 28, SideTop, AlignCenter, placement{SideBottom, 70, 12}},
		{"end alignment", box{300, 50, 80, 32}, 120, 40, SideBottom, AlignEnd, placement{SideBottom, 260, 86}},
		{"right side", box{20, 100, 80, 32}, 100, 40, SideRight, AlignStart, placement{SideRight, 104, 100}},
	}
	for _, c := range cases {
		got := resolve(c.anchor, c.w, c.h, view, c.side, c.align, 4)
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestResolveLargerThanViewport(t *testing.T) {
	got := resolve(box{10, 10, 20, 20}, 900, 900, box{0, 0, 100, 100}, SideBottom, AlignStart, 4)
	if got.X != collisionPadding {
		t.Errorf("an oversized layer is pinned to the padding edge, got x=%v", got.X)
	}
}

func TestOverlay(t *testing.T) {
	o := NewOverlay()
	var calls []bool
	cancel := o.OnChange(func() { calls = append(calls, o.IsOpen()) })
	o.Show()
	o.Show() // no change, no call
	o.Toggle()
	cancel()
	cancel() // safe twice
	o.Show()
	if len(calls) != 2 || !calls[0] || calls[1] {
		t.Fatalf("subscriber saw %v, want [true false]", calls)
	}
	if !o.IsOpen() {
		t.Fatal("overlay should be open")
	}
}

func TestSelectModel(t *testing.T) {
	m := NewSelectModel()
	var got []string
	m.OnChange(func(v string) { got = append(got, v) })
	m.addOption(&selectOption{value: "a", text: "Apple"})
	m.addOption(&selectOption{value: "b", text: "Banana"})
	m.addOption(&selectOption{value: "g", text: "Grapes", disabled: true})
	m.addOption(&selectOption{value: "p", text: "Pineapple"})
	m.activate()
	if m.active != 0 {
		t.Fatalf("opens on the first option, got %d", m.active)
	}
	m.move(+1)
	m.move(+1) // skips the disabled one
	if m.active != 3 {
		t.Fatalf("active = %d, want 3", m.active)
	}
	m.move(+1) // stops at the end
	if m.active != 3 {
		t.Fatalf("the highlight stops at the end, got %d", m.active)
	}
	m.chooseActive()
	if v, ok := m.Value(); !ok || v != "p" || m.Text() != "Pineapple" || len(got) != 1 {
		t.Fatalf("value = %q %v text %q callbacks %v", v, ok, m.Text(), got)
	}
	m.activate()
	if m.active != 3 {
		t.Fatalf("opens on the chosen option, got %d", m.active)
	}
	if !m.jump("b", 0) || m.active != 1 {
		t.Fatalf("jump b: active %d", m.active)
	}
	if m.jump("g", 0) {
		t.Fatal("a disabled option is not a typeahead target")
	}
}
