package oneapp

import (
	"net/url"
	"slices"
)

const maxVisited = 4096

// The visited links are those that match :visited in the app's pages, shared
// by all windows and kept while the app runs. An app built with
// [WithVisitedLinks] adds every link it follows; without it the history stays
// empty. These methods must be used on the UI goroutine.

// AddVisitedLink adds an absolute address, for instance from a list the app
// saved. It reports whether the history gained it.
func (a *App) AddVisitedLink(address string) bool {
	u, err := url.Parse(address)
	if !a.cfg.integration.visited || err != nil || !u.IsAbs() || len(address) > maxLinkLength ||
		len(a.ext.visited) >= maxVisited || slices.Contains(a.ext.visited, address) {
		return false
	}
	a.ext.visited = append(a.ext.visited, address)
	a.visitedChanged()
	return true
}

// LinkVisited reports whether an address is in the history.
func (a *App) LinkVisited(address string) bool { return slices.Contains(a.ext.visited, address) }

// VisitedLinks returns the history, oldest first.
func (a *App) VisitedLinks() []string { return slices.Clone(a.ext.visited) }

// ClearVisitedLinks forgets the history.
func (a *App) ClearVisitedLinks() {
	if len(a.ext.visited) > 0 {
		a.ext.visited = nil
		a.visitedChanged()
	}
}

// OnVisitedLinksChanged registers fn to run when the history changes.
// The returned function removes it.
func (a *App) OnVisitedLinksChanged(fn func()) (remove func()) {
	return a.visitedSubs.Add(fn)
}

func (a *App) visitedChanged() {
	for _, w := range a.windows {
		if !w.closed {
			w.doc.Page().SetVisitedURLs(a.ext.visited)
			w.doc.MarkDirty()
		}
	}
	for fn := range a.visitedSubs.All() {
		a.guard(FaultEventHandler, fn)
	}
}
