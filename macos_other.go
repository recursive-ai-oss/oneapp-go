//go:build !darwin || ios || (!amd64 && !arm64)

package oneapp

import (
	"context"

	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneplatform/shell"
)

func (a *App) startMacDesktop(context.Context) {}

func macMenuBar(*shell.Desktop) []menu.Item { return nil }

func macChooseMenuItem(*shell.Desktop, []string) bool { return false }

func macPanel(*shell.Desktop, string) (open, ended bool) { return false, false }
