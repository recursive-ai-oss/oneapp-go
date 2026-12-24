package oneapp

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"recursiveai.org/go/oneplatform/spelling"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// Spelling: text inputs, textareas and contenteditable elements are checked
// by package spelling of oneplatform (the system's checker on Windows and
// macOS, Hunspell dictionaries elsewhere), in the language of the element's
// lang attribute, else the app's, else the user's. The page decides what to
// check and draws the marks (HTML, "Spelling and grammar checking").

// WithSpellcheckLanguage sets the language of text that names none, as a tag
// such as "de-DE". The default is the user's ([spelling.UserLanguage]).
func WithSpellcheckLanguage(tag string) Option {
	return appOption(func(c *config) { c.SpellcheckLanguage = tag })
}

// WithSpellcheck turns spell checking on or off. On by default.
func WithSpellcheck(on bool) Option {
	return appOption(func(c *config) { c.NoSpellcheck = !on })
}

// SpellcheckState says whether words are being checked.
type SpellcheckState string

// The states of spell checking.
const (
	// SpellcheckOff means the app turned checking off.
	SpellcheckOff SpellcheckState = "off"
	// SpellcheckWaiting means no text has needed checking yet.
	SpellcheckWaiting SpellcheckState = "waiting"
	// SpellcheckActive means words are being checked.
	SpellcheckActive SpellcheckState = "active"
	// SpellcheckUnavailable means there is no dictionary for the last language
	// asked for.
	SpellcheckUnavailable SpellcheckState = "unavailable"
)

// SpellcheckStatus is the state of spell checking.
type SpellcheckStatus struct {
	// State says whether words are checked.
	State SpellcheckState
	// Language is the language last asked for.
	Language string
	// Reason says why checking is unavailable and what would fix it.
	Reason string
}

// OnSpellcheckStatusChanged registers fn to run on the UI goroutine when the
// state of spell checking changes. Call it on the UI goroutine.
// The returned function removes it.
func (a *App) OnSpellcheckStatusChanged(fn func(SpellcheckStatus)) (remove func()) {
	return a.onSpellcheck.Add(fn)
}

// SpellcheckStatus reports the state of spell checking. Call it from the UI
// goroutine.
func (a *App) SpellcheckStatus() SpellcheckStatus {
	if a.cfg.NoSpellcheck {
		return SpellcheckStatus{State: SpellcheckOff}
	}
	if a.spelling == nil || a.spelling.status.State == "" {
		return SpellcheckStatus{State: SpellcheckWaiting}
	}
	return a.spelling.status
}

// speller is the app's checkers and the person's choices about words.
type speller struct {
	app      *App
	checkers map[string]checker // by language asked for
	ignored  map[string]bool
	status   SpellcheckStatus
}

// checker is the checker of one language, or why there is none.
type checker struct {
	*spelling.Checker
	reason string
}

func (w *Window) initSpelling() {
	a := w.app
	if a.cfg.NoSpellcheck {
		return
	}
	if a.spelling == nil {
		a.spelling = &speller{app: a, checkers: map[string]checker{}, ignored: map[string]bool{}}
	}
	w.doc.Page().SetSpellingHost(&pageSpeller{w})
}

// pageSpeller answers one page's requests.
type pageSpeller struct{ w *Window }

// RequestCheck implements onerender.SpellingHost.
func (h *pageSpeller) RequestCheck(req onerender.SpellCheckRequest) bool {
	s := h.w.app.spelling
	lang := h.language(req)
	d := s.dictionary(lang)
	if d == nil {
		return false
	}
	var wrong []onerender.TextRange
	for _, r := range req.Words {
		word := req.Text[r.Start:r.End]
		if s.ignored[word] {
			continue
		}
		// A failing checker marks nothing.
		if bad, err := d.Check(word); err == nil && len(bad) > 0 {
			wrong = append(wrong, r)
		}
	}
	h.w.doc.Page().CompleteSpellCheck(req, wrong)
	h.w.repaint()
	return true
}

// RequestSuggestions implements onerender.SpellingHost.
func (h *pageSpeller) RequestSuggestions(m onerender.Misspelling, done func([]string)) bool {
	s := h.w.app.spelling
	d := s.dictionary(s.resolve(m.Language, h.declaresLang(m.Node)))
	if d == nil {
		return false
	}
	words, _ := d.Suggest(m.Text, 5)
	done(words)
	return true
}

// declaresLang reports whether the node or an ancestor has a lang attribute:
// the page calls text that names no language English.
func (h *pageSpeller) declaresLang(id onerender.NodeID) bool {
	for n := h.w.domNode(id); n != nil; n = n.Parent() {
		if v, ok := attrOf(n, "lang"); ok && v != "" {
			return true
		}
	}
	return false
}

func (h *pageSpeller) language(req onerender.SpellCheckRequest) string {
	return h.w.app.spelling.resolve(req.Language, h.declaresLang(req.Node))
}

func (s *speller) resolve(lang string, declared bool) string {
	if declared && lang != "" {
		return lang
	}
	return cmp.Or(s.app.cfg.SpellcheckLanguage, spelling.UserLanguage(), "en-US")
}

func (s *speller) dictionary(lang string) *spelling.Checker {
	c, seen := s.checkers[lang]
	if !seen {
		c = s.open(lang)
		s.checkers[lang] = c
	}
	if c.Checker == nil {
		s.setStatus(SpellcheckStatus{SpellcheckUnavailable, lang, c.reason})
		return nil
	}
	s.setStatus(SpellcheckStatus{State: SpellcheckActive, Language: lang})
	return c.Checker
}

func (s *speller) open(lang string) checker {
	c, err := spelling.New(spelling.WithLanguage(lang), spelling.WithWordList(s.app.wordList()))
	if err != nil && !errors.Is(err, spelling.ErrUnavailable) {
		// A word list that cannot be read does not stop the checking.
		c, err = spelling.New(spelling.WithLanguage(lang))
	}
	if err != nil {
		var u *spelling.UnavailableError
		if errors.As(err, &u) {
			return checker{reason: u.Reason}
		}
		return checker{reason: err.Error()}
	}
	return checker{Checker: c}
}

// close releases the checkers.
func (s *speller) close() {
	if s == nil {
		return
	}
	for _, c := range s.checkers {
		if c.Checker != nil {
			c.Close()
		}
	}
	clear(s.checkers)
}

func (s *speller) setStatus(v SpellcheckStatus) {
	if v == s.status {
		return
	}
	s.status = v
	// Posted: the page is checking its text as this is found out.
	a := s.app
	a.Post(func() {
		for fn := range a.onSpellcheck.All() {
			a.guard(FaultEventHandler, func() { fn(v) })
		}
	})
}

// wordList is where words added to the dictionary are kept between runs.
func (a *App) wordList() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, filepath.Base(a.cfg.ID), "dictionary.txt")
}

// recheck asks every window's page to check its text again.
func (s *speller) recheck() {
	for _, w := range s.app.windows {
		if !w.closed {
			w.doc.Page().InvalidateSpelling()
			w.repaint()
		}
	}
}

// add puts word in the app's list. Every open checker takes it, so each writes
// the whole list.
func (s *speller) add(word string) error {
	var errs []error
	for _, c := range s.checkers {
		if c.Checker != nil {
			errs = append(errs, c.Add(word))
		}
	}
	s.recheck()
	return errors.Join(errs...)
}

// misspellings lists the marked words of the page's text controls and hosts.
func (w *Window) misspellings() []markedWord {
	p := w.doc.Page()
	var out []markedWord
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if !n.IsElement() {
			return
		}
		if isField(n) || isEditable(n) {
			id := w.doc.PageID(n.ID())
			for _, m := range p.Misspellings(id) {
				out = append(out, markedWord{m, n})
			}
			return
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	walk(w.doc.Ref().Root())
	return out
}

type markedWord struct {
	m    onerender.Misspelling
	node *dom.Node
}

// misspellingBoxes finds where each marked word is by asking the page which
// word lies under points of its element.
func (w *Window) misspellingBoxes(words []markedWord) []changeset.Rect {
	p := w.doc.Page()
	boxes := make([]changeset.Rect, len(words))
	done := map[*dom.Node]bool{}
	probes := 0
	for _, mw := range words {
		if done[mw.node] {
			continue
		}
		done[mw.node] = true
		r, ok := w.doc.BoundingClientRect(mw.node.ID())
		if !ok {
			continue
		}
		for y := r.Y + 2; y < r.Y+r.H && probes < 100000; y += 4 {
			for x := r.X + 1; x < r.X+r.W && probes < 100000; x += 3 {
				probes++
				m, ok := p.MisspellingAt(x, y)
				if !ok {
					continue
				}
				for i, o := range words {
					if o.m != m {
						continue
					}
					b := &boxes[i]
					if b.W == 0 {
						*b = changeset.Rect{X: x, Y: y, W: 1, H: 1}
						continue
					}
					x0, y0 := min(b.X, x), min(b.Y, y)
					*b = changeset.Rect{X: x0, Y: y0, W: max(b.X+b.W, x+1) - x0, H: max(b.Y+b.H, y+1) - y0}
				}
			}
		}
	}
	return boxes
}

// spellingRows are the menu rows of the misspelled word under a point: its
// suggestions, then adding it to the dictionary or ignoring it.
func (w *Window) spellingRows(t textTarget, x, y float64) []editRow {
	s := w.app.spelling
	if s == nil || t.readOnly() {
		return nil
	}
	p := w.doc.Page()
	m, ok := p.MisspellingAt(x, y)
	if !ok {
		return nil
	}
	if t.kind == "field" {
		// The right click selects the word (its paragraph is one line).
		st, _ := p.State(t.id)
		lines := strings.Split(st.Value, "\n")
		if m.Paragraph < len(lines) && m.End <= len(lines[m.Paragraph]) {
			before := 0
			for _, l := range lines[:m.Paragraph] {
				before += utf16Len(l) + 1
			}
			from := before + utf16Len(lines[m.Paragraph][:m.Start])
			p.SetSelectionRange(t.id, from, from+utf16Len(m.Text), false)
		}
	}
	var rows []editRow
	p.SpellingSuggestions(m, func(words []string) {
		for _, word := range words {
			rows = append(rows, editRow{label: word, run: func() { p.ReplaceMisspelling(m, word) }})
		}
	})
	return append(rows,
		editRow{label: "Add to dictionary", run: func() {
			if err := s.add(m.Text); err != nil {
				w.errs = append(w.errs, err)
			}
		}},
		editRow{label: "Ignore", run: func() {
			s.ignored[m.Text] = true
			s.recheck()
		}})
}
