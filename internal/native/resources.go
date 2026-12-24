package native

// ResourceArrived tells the page that an address it was told to wait for now
// has an answer, good or bad, so that what depends on it is brought up to date.
func (d *Document) ResourceArrived(address string) {
	_ = d.Guard(func() { d.change(d.page.ResourceArrived(address)) })
	// The next paint delivers the load or error event, also when nothing moved.
	d.dirty = true
}
