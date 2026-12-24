// Package kit is the component kit: shadcn/ui-style components written with
// oneui, themed by design tokens.
//
// It depends only on oneui, so the same components run in a native window and
// in a browser page.
//
// [MarkdownEditor] is the kit's text entry: a markdown source editor that
// styles the syntax in place, in a full, a read-only and an autosizing mode
// (a message composer that submits on Ctrl+Enter). Its text model, the
// highlighter and the editing commands, is the markdown subpackage, which has
// no user-interface code.
//
// The oneui module has a ui/kit package of its own, built on a different
// component model; components for a oneapp application come from this one.
package kit

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate
