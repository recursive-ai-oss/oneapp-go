// Command mdeditor shows the kit's markdown editor in its three modes: a full
// editor, a read-only view of a message body, and an autosizing composer that
// submits on Ctrl+Enter (or Cmd+Enter) and shows what it sent in read-only
// editors. It runs as a native window, and with GOOS=js GOARCH=wasm as a page;
// see examples/browser for how to build and serve one.
package main
