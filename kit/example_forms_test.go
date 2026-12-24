package kit_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui/changeset"
)

// text is the text of the first element matching selector.
func text(doc interface{ Text(string) (string, error) }, selector string) string {
	s, err := doc.Text(selector)
	if err != nil {
		panic(err)
	}
	return s
}

func ExampleRadioGroup() {
	g := &kit.RadioGroup{Label: "Density", Value: "default", Items: []kit.ActionItem{
		{Value: "default", Label: "Default", ID: "d"}, {Value: "compact", Label: "Compact", ID: "c"},
	}, OnChange: func(v string) { fmt.Println("chosen:", v) }}
	doc, ctx := mount(g)
	_ = doc.Click("#c")
	_ = ctx.Commit()
	// Output: chosen: compact
}

func ExampleSlider() {
	s := &kit.Slider{ID: "vol", Label: "Volume", Max: 100, Step: 5, Value: 50,
		OnChange: func(v float64) { fmt.Println("volume:", v) }}
	doc, ctx := mount(s)
	_ = doc.PressOn("#vol", "ArrowRight", changeset.Modifiers(0))
	_ = ctx.Commit()
	// Output: volume: 55
}

func ExampleAccordion() {
	a := &kit.Accordion{Value: "a", Sections: []kit.AccordionSection{
		{Value: "a", Title: "First", Content: "one"}, {ID: "b", Value: "b", Title: "Second", Content: "two"},
	}}
	doc, ctx := mount(a)
	_ = doc.Click("#b button")
	_ = ctx.Commit()
	fmt.Println(text(doc, "[role=region]"))
	// Output: two
}

func ExamplePaginationBar() {
	p := &kit.PaginationBar{Page: 3, Count: 10, OnChange: func(n int) { fmt.Println("page:", n) }}
	doc, ctx := mount(p)
	_ = doc.Click(".next")
	_ = ctx.Commit()
	// Output: page: 4
}

func ExampleToggleGroup() {
	g := &kit.ToggleGroup{Label: "Format", Value: []string{"bold"}, Items: []kit.ActionItem{
		{Value: "bold", Label: "Bold"}, {Value: "italic", Label: "Italic", ID: "i"},
	}, OnChange: func(on []string) { fmt.Println("on:", on) }}
	doc, ctx := mount(g)
	_ = doc.Click("#i")
	_ = ctx.Commit()
	// Output: on: [bold italic]
}

func ExampleBreadcrumb() {
	doc, _ := mount(&kit.Breadcrumb{Items: []string{"Home", "Settings"}})
	fmt.Println(text(doc, "[aria-current=page]"))
	// Output: Settings
}

func ExampleAlert() {
	doc, _ := mount(&kit.Alert{Title: "Heads up"})
	fmt.Println(text(doc, "[role=alert]"))
	// Output: Heads up
}

func ExampleProgress() {
	doc, _ := mount(&kit.Progress{Value: 40, Label: "Upload"})
	bar, _ := doc.Query("[role=progressbar]")
	fmt.Println(bar != nil)
	// Output: true
}

func ExampleContextMenu() {
	m := &kit.ContextMenu{Label: "Page", Items: []kit.ActionItem{{Value: "back", Label: "Back"}}}
	doc, ctx := mount(m)
	_, _ = doc.Dispatch(".context > div", changeset.Event{Type: "contextmenu"})
	_ = ctx.Commit()
	fmt.Println(text(doc, "[role=menuitem]"))
	// Output: Back
}

func ExampleMenubar() {
	m := &kit.Menubar{Label: "Application", Menus: []kit.MenubarMenu{
		{ID: "file", Title: "File", Items: []kit.ActionItem{{Value: "new", Label: "New"}}},
	}, OnSelect: func(v string) { fmt.Println("run:", v) }}
	doc, ctx := mount(m)
	_ = doc.Click("[aria-controls=file]")
	_ = ctx.Commit()
	_ = doc.Click("#file [role=menuitem]")
	_ = ctx.Commit()
	// Output: run: new
}

func ExampleCommand() {
	c := &kit.Command{Label: "Commands", Items: []kit.ActionItem{{Value: "calendar", Label: "Calendar"}},
		OnSelect: func(v string) { fmt.Println("run:", v) }}
	doc, ctx := mount(c)
	_ = doc.Click("[role=option]")
	_ = ctx.Commit()
	// Output: run: calendar
}

func ExampleCombobox() {
	c := &kit.Combobox{ID: "fw", Label: "Framework", Items: []kit.ActionItem{{Value: "astro", Label: "Astro"}},
		OnChange: func(v string) { fmt.Println("picked:", v) }}
	doc, ctx := mount(c)
	_ = doc.Click("#fw")
	_ = ctx.Commit()
	_ = doc.Click("[role=option]")
	_ = ctx.Commit()
	// Output: picked: astro
}

func ExampleInputOTP() {
	o := &kit.InputOTP{Length: 4, Label: "Code", OnComplete: func(v string) { fmt.Println("complete:", v) }}
	doc, ctx := mount(o)
	_ = doc.Input("input", "1234", false)
	_ = ctx.Commit()
	// Output: complete: 1234
}

func ExampleResizable() {
	r := &kit.Resizable{Size: 50, Label: "Sidebar width", OnResize: func(v float64) { fmt.Println("size:", v) }}
	doc, ctx := mount(r)
	_ = doc.PressOn("[role=separator]", "ArrowRight", changeset.Modifiers(0))
	_ = ctx.Commit()
	// Output: size: 55
}

func ExampleCarousel() {
	c := &kit.Carousel{Slides: []string{"one", "two"},
		OnSelect: func(s kit.CarouselState) { fmt.Println("slide:", s.Index) }}
	doc, ctx := mount(c)
	_ = doc.Click(".next")
	_ = ctx.Commit()
	// Output: slide: 1
}

func ExampleButtonGroup() {
	doc, _ := mount(&kit.ButtonGroup{Label: "Mail actions"})
	g, _ := doc.Query("[role=group]")
	fmt.Println(doc.AccessibleName(g))
	// Output: Mail actions
}

func ExampleField() {
	doc, _ := mount(&kit.Field{For: "card", Label: "Card number", Description: "16 digits"})
	fmt.Println(text(doc, "#card-hint"))
	// Output: 16 digits
}

func ExampleSidebar() {
	s := &kit.Sidebar{Label: "Main", Items: []kit.ActionItem{{Value: "inbox", Label: "Inbox", ID: "nav"}},
		OnSelect: func(v string) { fmt.Println("page:", v) }}
	doc, ctx := mount(s)
	_ = doc.Click("#nav")
	_ = ctx.Commit()
	// Output: page: inbox
}

func ExampleTraceCollapsible() {
	tr := &kit.TraceCollapsible{Title: "Searched", Detail: "query: windows"}
	doc, ctx := mount(tr)
	_ = doc.Click("button")
	_ = ctx.Commit()
	fmt.Println(text(doc, "pre"))
	// Output: query: windows
}

func ExampleCodeBlock() {
	doc, ctx := mount(&kit.CodeBlock{Code: "go test ./...", OnCopy: func(code string) { fmt.Println("copy:", code) }})
	_ = doc.Click("button")
	_ = ctx.Commit()
	// Output: copy: go test ./...
}

func ExampleMessageScroller() {
	doc, _ := mount(&kit.MessageScroller{Label: "Output", Messages: []string{"ready"}})
	fmt.Println(text(doc, "[role=log]"))
	// Output: ready
}

func ExampleQuestionnaire() {
	q := &kit.Questionnaire{Questions: []kit.Question{{Text: "Plan?", Options: []string{"Free", "Team"}}},
		OnSubmit: func(r kit.QuestionnaireResult) { fmt.Println("answers:", r.Answers[0].Values) }}
	doc, ctx := mount(q)
	_ = doc.Click("[role=radio]")
	_ = ctx.Commit()
	_ = doc.Click(".primary")
	_ = ctx.Commit()
	// Output: answers: [Free]
}

func ExampleBarChart() {
	doc, _ := mount(&kit.BarChart{Label: "Visitors", Data: []kit.ChartPoint{{Label: "Jan", Value: 186}}})
	fmt.Println(text(doc, "caption"), text(doc, "tbody th"), text(doc, "tbody td"))
	// Output: Visitors Jan 186
}
