package main

import (
	"context"
	"path/filepath"
	"strings"

	"recursiveai.org/go/oneapp/internal/mobilebuild"
	"recursiveai.org/go/oneapp/internal/pack"
)

func cmdBuild(e *env, args []string) error {
	p, err := flags(nil, []string{"target", "output", "arch", "keystore"}).parse(args[1:])
	if err != nil {
		return err
	}
	target := p.flag["target"]
	if len(p.pos) != 1 || (target != mobilebuild.Android && target != mobilebuild.IOSSimulator) {
		return usagef("usage: oneapp build --target android|ios-simulator <dir> [--arch arm64,amd64] [--output DIR] [--keystore FILE.pem]")
	}
	project, err := pack.Load(p.pos[0])
	if err != nil {
		return err
	}
	o := mobilebuild.Options{Target: target, Dir: project.Dir, Output: p.flag["output"], Keystore: p.flag["keystore"],
		ID: project.ID, Name: project.Name, Version: project.Version}
	if o.Output == "" {
		o.Output = filepath.Join(project.Dir, "out")
	}
	if a := p.flag["arch"]; a != "" {
		o.Arches = strings.Split(a, ",")
	}
	path, err := mobilebuild.Build(context.Background(), o)
	if err != nil {
		return err
	}
	return printJSON(e.stdout, map[string]any{"path": path, "id": project.ID})
}
