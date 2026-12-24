package oneapp

import (
	"context"
)

func (a *App) systemOpenURL(ctx context.Context, address string) error {
	d, err := a.desktopShell(ctx)
	if err != nil {
		return err
	}
	return d.OpenURL(ctx, address)
}

func (a *App) systemOpenPath(ctx context.Context, action, path string) error {
	d, err := a.desktopShell(ctx)
	if err != nil {
		return err
	}
	if action == "reveal" {
		return d.RevealPath(ctx, path)
	}
	return d.OpenPath(ctx, path)
}
