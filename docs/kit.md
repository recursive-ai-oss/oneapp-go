# The component kit

Package `kit` holds components in the style of shadcn/ui: buttons, inputs,
selects, dialogs, menus, tables, charts, sidebars, a markdown editor and more.
The [reference](kit-reference.md) lists them all with their parameters, and
[pkg.go.dev](https://pkg.go.dev/recursiveai.org/go/oneapp/kit) has an example
for each.

Tell the generator about the kit, then use its components as tags:

```go
//go:generate go tool oneapp generate -use recursiveai.org/go/oneapp/kit
```

## A form

```go
package gallery

import (
    "recursiveai.org/go/oneapp/kit"
    "recursiveai.org/go/oneui"
)

// Profile is a small settings form made from kit components.
type Profile struct {
    oneui.Base
    // Name is the text field's value.
    Name string `oneui:"state"`
    // Updates is the switch.
    Updates bool `oneui:"state"`
    // Saved says what Save did.
    Saved string `oneui:"state"`

    // A model holds what a select or a dialog is doing; make one per control.
    role    *kit.SelectModel
    confirm *kit.Overlay
}

// NewProfile returns the form with its models.
func NewProfile() *Profile {
    return &Profile{role: kit.NewSelectModel(), confirm: kit.NewOverlay()}
}

// Role is the select's model, for the template.
func (p *Profile) Role() *kit.SelectModel { return p.role }

// Confirm is the dialog's model, for the template.
func (p *Profile) Confirm() *kit.Overlay { return p.confirm }

// Ask opens the dialog.
func (p *Profile) Ask() { p.confirm.Show() }

// Save closes the dialog and reports what was chosen.
func (p *Profile) Save() {
    role, _ := p.role.Value()
    p.SetSaved("Saved " + p.Name + " " + role)
    p.confirm.Hide()
}
```

```html
<Theme>
  <Card>
    <CardHeader><CardTitle>Profile</CardTitle></CardHeader>
    <CardContent>
      <Label For="name">Name</Label>
      <Input ID="name" Value="{Name}" OnChange="{func(s string) { SetName(s) }}" />
      <Switch ID="updates" Label="Send updates" Checked="{Updates}" OnChange="{func(on bool) { SetUpdates(on) }}" />
      <SelectBox Model="{Role()}" TriggerID="role" Label="Role" Placeholder="Choose a role">
        <SelectItem Model="{Role()}" Value="admin">Admin</SelectItem>
        <SelectItem Model="{Role()}" Value="member">Member</SelectItem>
      </SelectBox>
      <Button ID="ask" OnClick="{func() { Ask() }}">Save</Button>
      <p id="saved">{Saved}</p>
    </CardContent>
  </Card>
  <Dialog Model="{Confirm()}" Label="Save changes?">
    <DialogFooter>
      <Button ID="yes" OnClick="{func() { Save() }}">Save</Button>
    </DialogFooter>
  </Dialog>
</Theme>
```

Wrap the page in `Theme`, which declares the design tokens. Controls that keep
state between parts (a select, a dialog, tabs, a sidebar, a table) take a
*model* that you make once and keep on your component.

## Restyling

Tokens are CSS custom properties. Override them on an element inside the
`Theme`, for example `--primary` or `--radius`, and everything below follows.
For dark mode see [Appearance](appearance.md).

The kit depends only on oneui, so it also runs [in the browser](browser.md).
Its text model and code highlighter are usable without a window:

```go
for _, t := range highlight.Tokenize("func main() {}", highlight.Go) {
    log.Print(t.Start, t.Length, t.Kind)
}
blocks := markdown.Render("# Title\n\n- one")
```
