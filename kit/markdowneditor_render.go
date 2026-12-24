package kit

import (
	"strconv"
	"strings"
	"time"

	"recursiveai.org/go/oneapp/kit/markdown"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// mdRRun is a run of rendered text as the template sees it.
type mdRRun struct {
	Key   int
	Class string
	Text  string
	URL   string
	Link  bool
}

// mdBlk is one rendered block as the template sees it.
type mdBlk struct {
	Key       int
	Class     string
	Role      string
	Level     string
	Marker    string
	HasMarker bool
	Runs      []mdRRun
	HasRuns   bool
	IsCode    bool
	Code      string
	CopyLabel string
	IsTable   bool
	Head      []mdCell
	Body      []mdTableRow
}

// rendered reports whether the editor shows the text as a formatted document:
// a read-only editor does, unless Source asks for the markdown itself.
func (c *MarkdownEditor) rendered() bool { return c.ReadOnly && !c.Source }

// blockMode reports whether the template shows the rendered document.
func (c *MarkdownEditor) blockMode() bool {
	c.ensure()
	return c.rendered()
}

// blockList is the rendered blocks on show.
func (c *MarkdownEditor) blockList() []mdBlk {
	c.ensure()
	return c.blks
}

func runClass(r markdown.Inline) string {
	switch {
	case r.Code:
		return "ic"
	case r.URL != "" && r.Bold:
		return "a b"
	case r.URL != "":
		return "a"
	case r.Bold && r.Italic:
		return "b i"
	case r.Bold:
		return "b"
	case r.Italic:
		return "i"
	}
	return "t"
}

// buildBlocks rebuilds the rendered view from the text and the block
// selection.
func (c *MarkdownEditor) buildBlocks() {
	c.stale = false
	text := c.ed.Text()
	if !c.blocksOK || c.blocksText != text {
		c.blocks = markdown.Render(text)
		c.blocksText, c.blocksOK = text, true
		c.rsel = [2]int{-1, -1}
	}
	lo, hi := c.blockSel()
	blks := make([]mdBlk, len(c.blocks))
	for i, b := range c.blocks {
		bk := mdBlk{Key: i}
		cl := "rb"
		switch b.Kind {
		case markdown.BlockParagraph:
			cl += " para"
		case markdown.BlockHeading:
			cl += " h h" + strconv.Itoa(b.Level)
			bk.Role, bk.Level = "heading", strconv.Itoa(b.Level)
		case markdown.BlockItem:
			cl += " item d" + strconv.Itoa(b.Depth)
			bk.Marker, bk.HasMarker = b.Marker, true
		case markdown.BlockQuote:
			cl += " quote"
		case markdown.BlockCode:
			cl += " code"
			bk.IsCode, bk.Code, bk.CopyLabel = true, strings.TrimRight(b.Code, "\n"), "Copy"
			if c.copied[i] {
				bk.CopyLabel = "Copied"
				cl += " copied"
			}
		case markdown.BlockTable:
			cl += " tbl"
			bk.IsTable = true
			bk.Head = toCells(b.Table.Header, b.Table.Aligns)
			for r, row := range b.Table.Body {
				bk.Body = append(bk.Body, mdTableRow{Key: r, Cells: toCells(row, b.Table.Aligns)})
			}
		case markdown.BlockRule:
			cl += " rule"
		}
		for k, r := range b.Runs {
			bk.Runs = append(bk.Runs, mdRRun{Key: k, Class: runClass(r), Text: r.Text, URL: r.URL, Link: r.URL != ""})
		}
		bk.HasRuns = len(bk.Runs) > 0
		if i >= lo && i <= hi {
			cl += " sel"
		}
		bk.Class = cl
		blks[i] = bk
	}
	c.blks = blks
}

// blockSel returns the first and last selected block, or lo > hi for none.
func (c *MarkdownEditor) blockSel() (lo, hi int) {
	if c.rsel[0] < 0 || c.rsel[1] < 0 {
		return 0, -1
	}
	return min(c.rsel[0], c.rsel[1]), max(c.rsel[0], c.rsel[1])
}

// blockDown starts a selection of whole blocks: a press selects the block,
// Shift extends the selection to it, and dragging over more blocks adds them.
func (c *MarkdownEditor) blockDown(key int, e *oneui.Event) {
	c.ensure()
	e.PreventDefault() // keep the focus where it is and start no document selection
	e.StopPropagation()
	if e.Button != 0 || key < 0 || key >= len(c.blocks) {
		return
	}
	if e.Modifiers&changeset.ModShift != 0 && c.rsel[0] >= 0 {
		c.rsel[1] = key
	} else {
		c.rsel = [2]int{key, key}
	}
	c.Focus()
	c.changed(false)
}

// blockMove extends the selection while the primary button is held.
func (c *MarkdownEditor) blockMove(key int, e *oneui.Event) {
	if e.Buttons&1 == 0 || c.ed == nil || c.rsel[0] < 0 || c.rsel[1] == key || key >= len(c.blocks) {
		return
	}
	c.rsel[1] = key
	c.changed(false)
}

// openLink hands the destination of a clicked link to OnLink.
func (c *MarkdownEditor) openLink(url string, e *oneui.Event) {
	if e.Button != 0 {
		return
	}
	e.PreventDefault()
	if c.OnLink != nil && url != "" {
		c.OnLink(url)
	}
}

// copyBlock copies a rendered code block's body and shows "Copied" for a
// moment.
func (c *MarkdownEditor) copyBlock(key int, e *oneui.Event) {
	c.stopMouse(e)
	if key < 0 || key >= len(c.blocks) || c.blocks[key].Kind != markdown.BlockCode {
		return
	}
	c.clip().WriteText(strings.TrimRight(c.blocks[key].Code, "\n"))
	c.copied[key] = true
	if c.copiedT != nil {
		c.copiedT.Stop()
	}
	if t, err := c.SetTimeout(1200*time.Millisecond, func() {
		clear(c.copied)
		c.changed(false)
	}); err == nil {
		c.copiedT = t
	}
	c.changed(false)
}

// renderedKey handles a key press in the rendered view: Ctrl+A selects every
// block, Ctrl+C copies the markdown of the selected blocks and Escape
// clears the selection. Other keys are left to the host (scrolling).
func (c *MarkdownEditor) renderedKey(e *oneui.Event) {
	ctrl := e.Modifiers&(changeset.ModControl|changeset.ModMeta) != 0
	switch k := strings.ToLower(e.Key); {
	case ctrl && k == "a":
		e.PreventDefault()
		if len(c.blocks) > 0 {
			c.rsel = [2]int{0, len(c.blocks) - 1}
			c.changed(false)
		}
	case ctrl && (k == "c" || k == "insert"):
		e.PreventDefault()
		if s := c.SelectedMarkdown(); s != "" {
			c.clip().WriteText(s)
		}
	case k == "escape":
		if c.rsel[0] >= 0 {
			c.rsel = [2]int{-1, -1}
			c.changed(false)
		}
	}
}

// SelectedMarkdown returns the markdown source of the selected blocks in a
// rendered editor, and "" when none is selected or the editor shows source.
func (c *MarkdownEditor) SelectedMarkdown() string {
	c.ensure()
	lo, hi := c.blockSel()
	if !c.rendered() || lo > hi || hi >= len(c.blocks) {
		return ""
	}
	return c.blocksText[c.blocks[lo].Start:c.blocks[hi].End]
}
