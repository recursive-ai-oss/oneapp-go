package kit

import (
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// ListSelection says how many rows of a [VirtualList] can be selected.
type ListSelection uint8

// The selection modes. SelectNone, the zero value, makes a plain list; the
// others make a listbox.
const (
	SelectNone ListSelection = iota
	SelectOne
	SelectMany
)

// VirtualListModel is the data and state of a [VirtualList]: the list builds
// only the rows near the view and asks the model for them by index. Set the
// fields before the list mounts. After the data changes, call Inserted,
// Removed or Reset. A model is used from the UI goroutine.
type VirtualListModel struct {
	// Len is the number of rows. It is required.
	Len func() int
	// Key identifies row i, so that rows keep their selection and place when
	// others are inserted or removed above them. Nil means the index is the
	// identity.
	Key func(i int) string
	// Text is row i's text. Row, when set, is used instead.
	Text func(i int) string
	// Row builds the component shown in row i. A row's component is disposed
	// when it leaves the built range, so keep lasting state in the model.
	Row func(i int) oneui.Component
	// Selection is how many rows can be selected.
	Selection ListSelection
	// OnSelectionChange is called after the person changes the selection.
	OnSelectionChange func()
	// OnActivate is called for Enter or a double click on row i.
	OnActivate func(i int)

	selected map[string]bool
	active   int
	anchor   int
	views    []*VirtualList

	onChange listen.List[func(kind ListChange, index, count int)]
}

func (m *VirtualListModel) len() int {
	if m.Len == nil {
		return 0
	}
	return max(m.Len(), 0)
}

func (m *VirtualListModel) key(i int) string {
	if m.Key == nil {
		return strconv.Itoa(i)
	}
	return m.Key(i)
}

// Active returns the row the keys are on.
func (m *VirtualListModel) Active() int { return m.active }

// IsSelected reports whether the row with this key is selected.
func (m *VirtualListModel) IsSelected(key string) bool { return m.selected[key] }

// SelectedKeys returns the keys of the selected rows in no particular order.
func (m *VirtualListModel) SelectedKeys() []string {
	out := make([]string, 0, len(m.selected))
	for k := range m.selected {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Inserted tells the lists that count rows appeared before row index. Rows
// inserted above the view of a scrolled list do not move what is on screen.
func (m *VirtualListModel) Inserted(index, count int) {
	if count <= 0 {
		return
	}
	if m.active >= index && m.len() > count {
		m.active += count
	}
	if m.anchor >= index && m.len() > count {
		m.anchor += count
	}
	for _, v := range m.views {
		v.shift(index, count)
	}
	m.changed(ListInserted, index, count)
}

// Removed tells the lists that count rows from row index are gone.
func (m *VirtualListModel) Removed(index, count int) {
	if count <= 0 {
		return
	}
	fix := func(i int) int {
		switch {
		case i >= index+count:
			i -= count
		case i >= index:
			i = index
		}
		return max(min(i, m.len()-1), 0)
	}
	m.active, m.anchor = fix(m.active), fix(m.anchor)
	for _, v := range m.views {
		v.shift(index, -count)
	}
	m.changed(ListRemoved, index, count)
}

// Reset tells the lists that the rows changed in any way.
func (m *VirtualListModel) Reset() {
	m.active, m.anchor = max(min(m.active, m.len()-1), 0), max(min(m.anchor, m.len()-1), 0)
	for _, v := range m.views {
		v.reset()
	}
	m.changed(ListReset, 0, m.len())
}

// Replaced says count rows from index have new content.
func (m *VirtualListModel) Replaced(index, count int) {
	m.redraw()
	m.changed(ListReplaced, index, count)
}

// Invalidate says any row may have changed.
func (m *VirtualListModel) Invalidate() {
	m.redraw()
	m.changed(ListInvalidated, 0, m.len())
}

func (m *VirtualListModel) redraw() {
	for _, v := range m.views {
		v.reset()
	}
}

func (m *VirtualListModel) changed(kind ListChange, index, count int) {
	for f := range m.onChange.All() {
		f(kind, index, count)
	}
}

// ScrollToIndex scrolls row i to the top of the view, or as far as the end of
// the list allows. It works before the row exists.
func (m *VirtualListModel) ScrollToIndex(i int) {
	for _, v := range m.views {
		v.scrollTo(float64(max(i, 0)) * v.rowHeight())
	}
}

const virtualListCSS = `.virtual-list{position:relative;overflow:auto;outline:none;font-size:14px;line-height:20px;color:var(--foreground)}
.virtual-list.bordered{border:1px solid var(--border);border-radius:var(--radius)}
.virtual-list:focus-visible{border-color:var(--ring);box-shadow:0 0 0 3px color-mix(in srgb,var(--ring) 50%,transparent)}
.virtual-list>.space{position:relative}
.virtual-list>.space>.row{position:absolute;left:0;right:0;display:flex;align-items:center;box-sizing:border-box;padding:0 12px;white-space:nowrap;overflow:hidden}
.virtual-list[role="listbox"]>.space>.row{cursor:default}
.virtual-list[role="listbox"]>.space>.row:hover{background:var(--accent)}
.virtual-list>.space>.row[aria-selected="true"]{background:var(--accent);color:var(--accent-foreground)}
.virtual-list:focus-visible>.space>.row.active{box-shadow:inset 0 0 0 2px var(--ring)}`

const (
	defaultRowHeight  = 36
	defaultListHeight = 384 // 24rem
	defaultOverscan   = 6
	maxBuiltRows      = 400
)

var virtualListSeq atomic.Int64

type listRow struct {
	node   changeset.NodeID
	text   changeset.NodeID
	comp   oneui.Component
	clicks []oneui.Listener
	index  int
	key    string
	shown  string
	sel    bool
	act    bool
	cells  []*tableCell
}

// VirtualList shows any number of rows of one height and builds only the ones
// in view, a few more on each side. Rows carry aria-posinset and
// aria-setsize, so assistive technology hears the true length. With a
// selection mode it is a listbox: Up, Down, Page Up, Page Down, Home and End
// move the active row, Space toggles (many), Shift extends, Ctrl+A selects
// all and Enter activates.
type VirtualList struct {
	oneui.Base
	// Model is required.
	Model *VirtualListModel `oneui:"param"`
	// ID is the element's id; Label its accessible name.
	ID    string `oneui:"param"`
	Label string `oneui:"param"`
	// Height is the box's height in CSS pixels (default 384).
	Height float64 `oneui:"param"`
	// RowHeight is each row's height in CSS pixels (default 36).
	RowHeight float64 `oneui:"param"`
	// Overscan is the number of rows built beyond each edge (default 6).
	Overscan int `oneui:"param"`
	// Bordered draws a border round the box.
	Bordered bool `oneui:"param"`
	// Grid makes the list a grid of rows.
	Grid bool `oneui:"param"`
	// Width is the list's width in pixels; zero fills the container.
	Width float64 `oneui:"param"`

	box, space changeset.NodeID
	rows       []*listRow // ascending by index
	top, view  float64
	seq        int64
	// table makes the list the body of a [DataTable].
	table *tableBody
}

func (l *VirtualList) rowHeight() float64 {
	if l.RowHeight > 0 {
		return l.RowHeight
	}
	return defaultRowHeight
}

// Build creates the box and the rows of its first view.
func (l *VirtualList) Build(parent, before oneui.NodeID) {
	c := l.Context()
	c.AddStyleSheet("kit-virtual-list", virtualListCSS)
	l.seq = virtualListSeq.Add(1)
	if l.view = l.Height; l.view <= 0 {
		l.view = defaultListHeight
	}
	l.box = c.CreateElement("div")
	class := "virtual-list"
	if l.Bordered {
		class += " bordered"
	}
	c.SetAttribute(l.box, "class", class)
	c.SetAttribute(l.box, "tabindex", "0")
	if l.ID != "" {
		c.SetAttribute(l.box, "id", l.ID)
	}
	if l.Label != "" {
		c.SetAttribute(l.box, "aria-label", l.Label)
	}
	role := "list"
	if l.Model != nil && l.Model.Selection != SelectNone {
		role = "listbox"
		if l.Model.Selection == SelectMany {
			c.SetAttribute(l.box, "aria-multiselectable", "true")
		}
	}
	if l.Grid {
		role = "grid"
	}
	if l.table != nil {
		role = "rowgroup"
		c.RemoveAttribute(l.box, "aria-multiselectable")
	}
	c.SetAttribute(l.box, "role", role)
	c.SetStyle(l.box, "height", px(l.view))
	if l.Width > 0 {
		c.SetStyle(l.box, "width", px(l.Width))
		c.SetStyle(l.box, "box-sizing", "border-box")
	}
	c.SetStyle(l.box, "box-sizing", "border-box")
	l.space = c.CreateElement("div")
	c.SetAttribute(l.space, "class", "space")
	if l.table != nil {
		c.SetAttribute(l.space, "role", "presentation")
	}
	c.Insert(l.box, l.space, oneui.Append)
	c.Insert(parent, l.box, before)
	l.Adopt(l.box)
	c.AddListener(l.box, "scroll", func(*changeset.Event) { l.scrolled() })
	c.AddListener(l.box, "keydown", l.key)
	if m := l.Model; m != nil {
		m.views = append(m.views, l)
		l.AtDispose(func() { m.views = slices.DeleteFunc(m.views, func(v *VirtualList) bool { return v == l }) })
	}
}

// Update does nothing: the list follows its model's notifications.
func (l *VirtualList) Update(uint64) {}

// OnMounted builds the rows and measures the box.
func (l *VirtualList) OnMounted() {
	l.Batch(l.render)
	if m, ok, err := l.Context().ScrollMetrics(l.box); err == nil && ok && m.ClientHeight > 0 {
		l.view = m.ClientHeight
		l.Batch(l.render)
	}
}

func (l *VirtualList) scrolled() {
	m, ok, err := l.Context().ScrollMetrics(l.box)
	if err != nil || !ok {
		return
	}
	l.top = m.ScrollTop
	if m.ClientHeight > 0 {
		l.view = m.ClientHeight
	}
	l.render()
}

// scrollTo moves the view to offset y, held inside the content.
func (l *VirtualList) scrollTo(y float64) {
	if !l.IsMounted() || l.Model == nil {
		return
	}
	y = max(min(y, float64(l.Model.len())*l.rowHeight()-l.view), 0)
	l.top = y
	l.Batch(func() {
		l.render()
		l.Context().ScrollTo(l.box, nil, &y, oneui.BehaviorInstant)
	})
}

// shift follows rows inserted (count > 0) or removed (count < 0) at index.
func (l *VirtualList) shift(index, count int) {
	if !l.IsMounted() {
		return
	}
	h := l.rowHeight()
	first := int(l.top / h)
	// Rows above the view of a scrolled list leave what is on screen in place.
	if l.top > 0 && index <= first {
		moved := count
		if count < 0 {
			moved = -min(-count, first-index+1)
		}
		l.scrollTo(l.top + float64(moved)*h)
		return
	}
	l.Batch(l.render)
}

func (l *VirtualList) reset() {
	if !l.IsMounted() {
		return
	}
	l.Batch(func() {
		if l.Model.Key == nil {
			for _, r := range l.rows {
				l.drop(r)
			}
			l.rows = nil
		}
		l.scrollTo(l.top)
	})
}

func (l *VirtualList) drop(r *listRow) {
	for _, x := range r.clicks {
		x.Remove()
	}
	for _, cell := range r.cells {
		if cell.comp != nil {
			if err := l.Unmount(cell.comp); err != nil {
				l.Context().Report(err)
			}
		}
	}
	if r.comp != nil {
		if err := l.Unmount(r.comp); err != nil {
			l.Context().Report(err)
		}
	}
	l.Context().Remove(r.node)
}

func (l *VirtualList) rowID(i int) string {
	return "vl" + strconv.FormatInt(l.seq, 10) + "-" + strconv.Itoa(i)
}

// render brings the built rows in line with the view and the model.
func (l *VirtualList) render() {
	m, c := l.Model, l.Context()
	if m == nil {
		return
	}
	n, h := m.len(), l.rowHeight()
	c.SetStyle(l.space, "height", px(float64(n)*h))
	if l.table != nil {
		// The heading is the grid's first row.
		c.SetAttribute(l.table.grid, "aria-rowcount", strconv.Itoa(n+1))
	}
	if l.Grid {
		c.SetAttribute(l.box, "aria-rowcount", strconv.Itoa(n))
	}
	over := l.Overscan
	if over <= 0 {
		over = defaultOverscan
	}
	top := max(min(l.top, float64(n)*h-l.view), 0)
	first := max(int(top/h)-over, 0)
	last := min(int((top+l.view)/h)+1+over, n, first+maxBuiltRows)

	old := make(map[string]*listRow, len(l.rows))
	for _, r := range l.rows {
		old[r.key] = r
	}
	rows := make([]*listRow, 0, max(last-first, 0))
	keys := make([]string, 0, cap(rows))
	for i := first; i < last; i++ {
		keys = append(keys, m.key(i))
	}
	kept := make(map[string]bool, len(keys))
	for _, k := range keys {
		kept[k] = old[k] != nil
	}
	for _, r := range l.rows {
		if !kept[r.key] {
			l.drop(r)
		}
	}
	// Build from the end so that each new row goes before its successor.
	next := oneui.NodeID(oneui.Append)
	for i := last - 1; i >= first; i-- {
		k := keys[i-first]
		r := old[k]
		fresh := r == nil
		if fresh {
			r = &listRow{key: k, index: -1, node: c.CreateElement("div")}
			c.SetAttribute(r.node, "class", "row")
			role := "option"
			switch {
			case l.table != nil, l.Grid:
				role = "row"
			case m.Selection == SelectNone:
				role = "listitem"
			}
			c.SetAttribute(r.node, "role", role)
			if m.Selection != SelectNone {
				c.SetAttribute(r.node, "aria-selected", "false")
				r.clicks = []oneui.Listener{
					c.AddListener(r.node, "click", func(e *changeset.Event) { l.click(r.index, e) }),
					c.AddListener(r.node, "dblclick", func(*changeset.Event) { l.activate(r.index) }),
				}
			}
			c.SetStyle(r.node, "height", px(h))
			if l.table != nil {
				l.table.build(l, r)
			} else if m.Row == nil {
				r.text = c.CreateText("")
				c.Insert(r.node, r.text, oneui.Append)
			}
			c.Insert(l.space, r.node, next)
		}
		old[k] = nil
		if r.index != i {
			r.index = i
			c.SetAttribute(r.node, "id", l.rowID(i))
			c.SetAttribute(r.node, "data-index", strconv.Itoa(i))
			if l.table != nil {
				c.SetAttribute(r.node, "aria-rowindex", strconv.Itoa(i+2))
			} else if l.Grid {
				c.SetAttribute(r.node, "aria-rowindex", strconv.Itoa(i+1))
			} else {
				c.SetAttribute(r.node, "aria-posinset", strconv.Itoa(i+1))
			}
			c.SetStyle(r.node, "top", px(float64(i)*h))
		}
		if l.table == nil && !l.Grid {
			c.SetAttribute(r.node, "aria-setsize", strconv.Itoa(n))
		}
		if l.table != nil {
			l.table.fill(l, r, i, fresh)
		} else if m.Row != nil {
			if fresh {
				r.comp = m.Row(i)
				if err := l.Mount(r.node, r.comp, oneui.Append); err != nil {
					c.Report(err)
					r.comp = nil
				}
			}
		} else if m.Text != nil {
			if t := m.Text(i); t != r.shown {
				r.shown = t
				c.SetText(r.text, t)
			}
		}
		if m.Selection != SelectNone {
			if sel := m.selected[k]; sel != r.sel {
				r.sel = sel
				c.SetAttribute(r.node, "aria-selected", boolStr(sel))
			}
			if act := i == m.active; act != r.act {
				r.act = act
				c.SetClass(r.node, "active", act)
			}
		}
		rows = append(rows, r)
		next = r.node
	}
	slices.Reverse(rows)
	l.rows = rows
	if m.Selection != SelectNone {
		if m.active >= first && m.active < last {
			c.SetAttribute(l.box, "aria-activedescendant", l.rowID(m.active))
		} else {
			c.RemoveAttribute(l.box, "aria-activedescendant")
		}
	}
}

func (l *VirtualList) changed() {
	for _, v := range l.Model.views {
		v.Batch(v.render)
	}
	if fn := l.Model.OnSelectionChange; fn != nil {
		fn()
	}
}

// selectRange selects the rows from the anchor to i only.
func (m *VirtualListModel) selectRange(i int) {
	lo, hi := min(m.anchor, i), max(m.anchor, i)
	m.selected = make(map[string]bool, hi-lo+1)
	for j := lo; j <= hi; j++ {
		m.selected[m.key(j)] = true
	}
}

func (m *VirtualListModel) toggle(i int) {
	k := m.key(i)
	if m.selected[k] {
		delete(m.selected, k)
		return
	}
	if m.selected == nil {
		m.selected = map[string]bool{}
	}
	m.selected[k] = true
}

func (l *VirtualList) click(i int, e *changeset.Event) {
	m := l.Model
	if i < 0 || i >= m.len() {
		return
	}
	m.active = i
	switch {
	case m.Selection == SelectMany && e.Modifiers&(changeset.ModControl|changeset.ModMeta) != 0:
		m.anchor = i
		m.toggle(i)
	case m.Selection == SelectMany && e.Modifiers&changeset.ModShift != 0:
		m.selectRange(i)
	default:
		m.anchor = i
		m.selected = map[string]bool{m.key(i): true}
	}
	l.changed()
}

func (l *VirtualList) activate(i int) {
	if fn := l.Model.OnActivate; fn != nil && i >= 0 && i < l.Model.len() {
		fn(i)
	}
}

func (l *VirtualList) key(e *changeset.Event) {
	m := l.Model
	if m == nil || m.len() == 0 {
		return
	}
	n, h := m.len(), l.rowHeight()
	page := max(int(l.view/h), 1)
	cur := m.active
	if m.Selection == SelectNone {
		cur = int(l.top / h)
	}
	to := cur
	switch e.Key {
	case "ArrowDown":
		to++
	case "ArrowUp":
		to--
	case "PageDown":
		to += page
	case "PageUp":
		to -= page
	case "Home":
		to = 0
	case "End":
		to = n - 1
	case " ":
		if m.Selection == SelectMany {
			e.PreventDefault()
			m.anchor = m.active
			m.toggle(m.active)
			l.changed()
		}
		return
	case "Enter":
		if m.Selection != SelectNone {
			e.PreventDefault()
			m.selected = map[string]bool{m.key(m.active): true}
			l.changed()
			l.activate(m.active)
		}
		return
	default:
		if m.Selection == SelectMany && strings.EqualFold(e.Key, "a") && e.Modifiers&(changeset.ModControl|changeset.ModMeta) != 0 {
			e.PreventDefault()
			m.anchor = 0
			m.selectRange(n - 1)
			l.changed()
		}
		return
	}
	e.PreventDefault()
	to = max(min(to, n-1), 0)
	if m.Selection == SelectNone {
		l.scrollTo(float64(to) * h)
		return
	}
	m.active = to
	switch {
	case m.Selection == SelectOne:
		m.anchor = to
		m.selected = map[string]bool{m.key(to): true}
	case e.Modifiers&changeset.ModShift != 0:
		m.selectRange(to)
	}
	// Bring the active row into view before the rows are built around it.
	switch y := float64(to) * h; {
	case y < l.top:
		l.scrollTo(y)
	case y+h > l.top+l.view:
		l.scrollTo(y + h - l.view)
	}
	if m.Selection == SelectOne || e.Modifiers&changeset.ModShift != 0 {
		l.changed()
	} else {
		l.render()
	}
}

// ListChange says what a [VirtualListModel] was told about its rows.
type ListChange string

// The changes, named for the method that reports each.
const (
	ListInserted    ListChange = "Inserted"
	ListRemoved     ListChange = "Removed"
	ListReplaced    ListChange = "Replaced"
	ListInvalidated ListChange = "Invalidated"
	ListReset       ListChange = "Reset"
)

// OnChange calls fn after Inserted, Removed, Replaced, Invalidate or
// Reset with what changed and the rows concerned.
// The returned function removes the listener.
func (m *VirtualListModel) OnChange(fn func(kind ListChange, index, count int)) (remove func()) {
	return m.onChange.Add(fn)
}
