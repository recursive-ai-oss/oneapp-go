package kit

import (
	"strconv"

	"recursiveai.org/go/oneui"
)

// PaginationBar is Previous, the page numbers and Next; the current page has
// aria-current=page.
type PaginationBar struct {
	oneui.Base
	// ID is the bar's element id.
	ID string `oneui:"param"`
	// Page is the current page, from 1; Count the number of pages.
	Page  int `oneui:"param"`
	Count int `oneui:"param"`
	// Siblings is how many pages show on each side of the current one; zero
	// means 1.
	Siblings int `oneui:"param"`
	// Label names the nav element; empty means "pagination".
	Label string `oneui:"param"`
	// OnChange is asked for another page; set Page from it.
	OnChange func(int) `oneui:"param"`
}

type pageRow struct {
	N   int
	On  bool
	Key string
}

// Gap reports whether the entry stands for pages left out.
func (r pageRow) Gap() bool { return r.N == 0 }

// name is the page's number as text.
func (r pageRow) Name() string { return strconv.Itoa(r.N) }

// Current is aria-current=page for the current page, else absent.
func (r pageRow) Current() string {
	if r.On {
		return "page"
	}
	return ""
}

// pages are the numbered links.
func (p *PaginationBar) pages() []pageRow {
	siblings := p.Siblings
	if siblings <= 0 {
		siblings = 1
	}
	return pageItems(p.Page, max(p.Count, 0), min(siblings, 50))
}

// atStart and AtEnd disable Previous and Next.
func (p *PaginationBar) atStart() bool { return p.Page <= 1 }
func (p *PaginationBar) atEnd() bool   { return p.Page >= p.Count }

func (p *PaginationBar) to(n int) {
	if n >= 1 && n <= p.Count && n != p.Page && p.OnChange != nil {
		p.OnChange(n)
	}
}

// name is the nav element's accessible name.
func (p *PaginationBar) name() string {
	if p.Label == "" {
		return "pagination"
	}
	return p.Label
}

// name is the nav element's accessible name.
func (p *Pagination) name() string {
	if p.Label == "" {
		return "pagination"
	}
	return p.Label
}
