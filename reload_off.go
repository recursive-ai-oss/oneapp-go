//go:build !oneapp_debug

package oneapp

// reloader is absent from builds without the oneapp_debug tag: release builds
// carry no watcher and no template compiler.
type reloader struct{}

func (a *App) startReload() {
	_ = registeredReload // only a development build reads it
	a.reloader = nil
}
func (a *App) stopReload() {}

func (a *App) reloadVerb(c *call) (any, error) {
	if ok, _ := c.boolean("wait", false); ok {
		return nil, vErr(codeUnavailable, "this build has no hot reload")
	}
	return map[string]any{"enabled": false, "generation": 0, "pending": false, "last": nil}, nil
}
