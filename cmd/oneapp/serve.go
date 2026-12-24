package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	"recursiveai.org/go/oneapp/internal/pack"
)

// cmdServe builds the project's browser form and serves it on this machine,
// for trying it in a browser during development. It runs until interrupted.
func cmdServe(e *env, args []string) error {
	p, err := flags(nil, []string{"port"}).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) > 1 {
		return usagef("usage: oneapp serve [dir] [--port N]")
	}
	dir := "."
	if len(p.pos) == 1 {
		dir = p.pos[0]
	}
	port, _, err := p.int("port")
	if err != nil {
		return err
	}
	if port < 0 || port > 65535 {
		return usagef("--port is 0 (any free port) to 65535")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	out, err := os.MkdirTemp("", "oneapp-serve-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(out)
	site, err := pack.Package(ctx, pack.PackageOptions{Dir: dir, Format: "web", Output: out})
	if err != nil {
		return err
	}
	// Loopback only: this is a development server, not a way to publish.
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return &failError{"listen_failed", err.Error()}
	}
	if err := printJSON(e.stdout, map[string]any{"url": "http://" + l.Addr().String() + "/", "folder": site.Folder}); err != nil {
		l.Close()
		return err
	}
	return serveSite(ctx, l, site.Folder)
}

// serveSite serves folder on l until ctx ends.
func serveSite(ctx context.Context, l net.Listener, folder string) error {
	s := &http.Server{Handler: siteHandler(folder), ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	s.Close()
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func siteHandler(folder string) http.Handler {
	files := http.FileServer(http.Dir(folder))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The next build must be seen.
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
