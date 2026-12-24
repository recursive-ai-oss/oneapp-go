# PDF and printing

## Print

```go
w.Print(func(r oneapp.PrintResult, err error) {
    switch {
    case errors.Is(err, shell.ErrCanceled):
    case err != nil:
        log.Print(err)
    default:
        log.Print(r.Pages, " pages")
    }
})
```

This shows the system's dialog. Ctrl+P (Command+P) does the same
(`WithPrintShortcut`). From a component: `host.Of(ctx).Print`.

## Write a PDF

```go
f, err := os.Create("report.pdf")
if err != nil {
    return
}
defer f.Close()
pages, err := w.PrintPDF(ctx, f, oneapp.PrintOptions{Paper: oneapp.PaperA4, Title: "Report"})
```

The page is laid out again for the paper with `@media print` and `@page` rules,
as text that can be selected, with a structure tree for screen readers. Form
values are written as they are. `PrintOptions.Selector` prints one element and
`OnDiagnostic` says what was only approximated.

PDF files are not signed here; see
[onepdf](https://pkg.go.dev/recursiveai.org/go/onepdf).

## Show PDFs in a page

`iframe`, `object` and `embed` elements can show PDFs. The viewer is a package
of its own, so apps that show none do not carry the PDF engine.

```go
v, err := pdfembed.New(pdfembed.Options{})
if err != nil {
    log.Fatal(err)
}
err = oneapp.Run(
    oneapp.WithHTML(`<embed src="report.pdf" type="application/pdf" style="width:100%;height:480px">`),
    oneapp.WithBaseURL("file:///home/ada/reports/"),
    oneapp.WithDocumentViewer(v),
)
```

Pages show one under the other, at most as wide as the element, which scrolls
them. `report.pdf#page=2` opens at page 2.

Files in the folder of the base address and under it, and the app's resources,
are read; symbolic links are followed before the check. For anything else
supply the bytes with `WithDocumentSource`, or decide with `WithDocumentRule`.

- `pdfembed.Options`: `DPI` (144), `MaxPages` (100), `MaxBytes` (64 MiB),
  `Password`, `Background`, `Ground`.
- A page holds at most 64 documents and 256 MiB of them.
- Pages are pictures: no text selection, search or links.
- A `data:` address with a PDF is not supported.
- In a window only; a browser shows the PDF itself.
