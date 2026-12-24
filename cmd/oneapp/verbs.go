package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// appVerbs are the verbs that have a command of their own name besides the
// ones written out in main.go.
var appVerbs = []string{
	"a11y", "appearance", "autofill", "autofill_fill", "autostart", "clipboard", "close_window", "compose", "computed_style",
	"cursor", "displays", "document_open", "drag", "edit_menu", "element", "export_pdf", "find", "focus", "fonts", "gpu_simulate_loss",
	"keep_above", "lifecycle", "long_press", "memory", "menu_bar", "native_dialog", "opened_files", "opened_urls", "os_drop",
	"page_text", "pen", "permission", "power", "press_hotkey", "print", "quit", "reload", "resize", "route", "secret_get",
	"selection", "speech", "spelling", "status", "taskbar_status", "touchpad", "update", "url_open", "wheel", "window_state",
	"windows", "zoom",
}

// verbHelp follows the command list: the forms that take positional words.
const verbHelp = `
  oneapp query <selector> [--limit N] [--hovered]
  oneapp hover <selector>          oneapp hover --at X,Y
  oneapp export-pdf [--selector S] [--out FILE] [--page a4|letter] [--margin PX] [--untagged] [--no-print-styles] [--title T]
  oneapp autofill 
  oneapp autofill-fill <text> --id N | --selector S
  oneapp status 

Any other verb of the app is a command too, with --name value options typed
from the app's own description of the verb, or one JSON object:
  `

func printVerbHelp(e *env) {
	fmt.Fprint(e.stdout, verbHelp)
	for _, v := range appVerbs {
		fmt.Fprint(e.stdout, strings.ReplaceAll(v, "_", "-"), " ")
	}
	fmt.Fprintln(e.stdout, "double-click os-drop")
}

func isAppVerb(name string) bool {
	return slices.Contains(appVerbs, strings.ReplaceAll(name, "-", "_"))
}

// verbSchema is what an app says about one verb's arguments.
type verbSchema map[string]struct {
	Type any `json:"type"`
}

func schemaOf(c *conn, verb string) (verbSchema, error) {
	raw, err := c.call("tools/list", map[string]any{}, 30*time.Second)
	if err != nil {
		return nil, err
	}
	var list struct {
		Tools []struct {
			Name   string `json:"name"`
			Schema struct {
				Properties verbSchema `json:"properties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("the app's verb list cannot be read: %w", err)
	}
	for _, t := range list.Tools {
		if t.Name == verb {
			return t.Schema.Properties, nil
		}
	}
	return nil, usagef("the app has no verb %q", verb)
}

// typed turns the text of an option into the value the schema asks for.
func typed(name, text string, kind any) (any, error) {
	bad := usagef("--%s cannot be %q", name, text)
	switch kind {
	case "string":
		return text, nil
	case "boolean":
		if text != "true" && text != "false" {
			return nil, bad
		}
		return text == "true", nil
	case "integer":
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, bad
		}
		return n, nil
	case "number":
		f, err := strconv.ParseFloat(text, 64)
		if err != nil || !json.Valid([]byte(text)) {
			return nil, bad
		}
		return f, nil
	case "array", "object":
		if !json.Valid([]byte(text)) {
			return nil, bad
		}
		return json.RawMessage(text), nil
	}
	// Any type: JSON when it reads as JSON, else the text.
	if json.Valid([]byte(text)) {
		return json.RawMessage(text), nil
	}
	return text, nil
}

// cmdAnyVerb runs `oneapp <verb> [word] [--name value]...`.
func cmdAnyVerb(e *env, args []string) error {
	verb := strings.ReplaceAll(args[0], "-", "_")
	opts := map[string]string{}
	switches := map[string]bool{}
	var words []string
	var order []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		name, ok := strings.CutPrefix(a, "--")
		if !ok {
			words = append(words, a)
			continue
		}
		name, value, has := strings.Cut(name, "=")
		if verb == "export_pdf" && (name == "untagged" || name == "no-print-styles") {
			switches[name] = true
			continue
		}
		if !has {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return usagef("--%s needs a value", name)
			}
			i++
			value = args[i]
		}
		opts[name] = value
		order = append(order, name)
	}
	p := &parsed{flag: map[string]string{}, set: map[string]bool{}}
	if v, ok := opts["app"]; ok {
		p.flag["app"] = v
	}
	c, err := session(p)
	if err != nil {
		return err
	}
	schema, err := schemaOf(c, verb)
	c.close()
	if err != nil {
		return err
	}
	out := ""
	if verb == "export_pdf" {
		if out = opts["out"]; out == "" {
			out = "export.pdf"
		}
		if out, err = filepath.Abs(out); err != nil {
			return err
		}
	}
	a := map[string]any{}
	for _, name := range order {
		text := opts[name]
		switch {
		case name == "app" || name == "out" && verb == "export_pdf":
			continue
		case name == "window":
			a[name] = windowValue(text)
			continue
		}
		prop, ok := schema[name]
		if !ok {
			var names []string
			for n := range schema {
				names = append(names, "--"+n)
			}
			slices.Sort(names)
			return usagef("%s takes no --%s; it takes %s", args[0], name, strings.Join(names, " "))
		}
		if a[name], err = typed(name, text, prop.Type); err != nil {
			return err
		}
	}
	switch {
	case verb == "export_pdf" && len(words) == 0:
		a["path"] = out
		if switches["untagged"] {
			a["tagged"] = false
		}
		if switches["no-print-styles"] {
			a["printStyles"] = false
		}
	case verb == "autofill_fill" && len(words) == 1:
		a["text"] = words[0]
	case len(words) == 1 && strings.HasPrefix(words[0], "{"):
		if err := json.Unmarshal([]byte(words[0]), &a); err != nil {
			return usagef("the arguments must be a JSON object: %v", err)
		}
	case len(words) > 0:
		return usagef("%s takes its arguments as --name value options", args[0])
	}
	return invoke(e, p, verb, a, 60*time.Second)
}
