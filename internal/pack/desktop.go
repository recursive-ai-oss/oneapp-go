package pack

import (
	"strings"
)

// desktopEscape escapes a string value (Desktop Entry Specification, "Value
// types"): backslash, newline, tab and carriage return.
func desktopEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(s)
}

// execQuote quotes one argument of an Exec line (Desktop Entry Specification,
// "The Exec key"): reserved characters force double quotes, inside which ",
// `, $ and \ take a backslash, which the string escaping then doubles; a
// percent sign is written %%.
func execQuote(a string) string {
	a = strings.ReplaceAll(a, "%", "%%")
	if a == "" || strings.ContainsAny(a, " \t\n\"'\\><~|&;$*?#()`") {
		q := strings.NewReplacer(`"`, `\"`, "`", "\\`", "$", `\$`, `\`, `\\`).Replace(a)
		a = `"` + q + `"`
	}
	return strings.ReplaceAll(a, `\`, `\\`)
}

// Entry is a desktop entry to write.
type Entry struct {
	Name, Comment, Categories string
	// Exec is the command line without field codes; %U is added.
	Exec string
	// Icon is the icon name (the id) or empty.
	Icon string
	// WMClass is the StartupWMClass: the id the app's windows carry.
	WMClass string
	// MimeTypes are the media types the program opens.
	MimeTypes []string
	// Extra holds more key=value lines, such as X-OneApp-AppImage.
	Extra [][2]string
}

// Text renders the entry as a .desktop file. Key order is fixed.
func (e Entry) Text() string {
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\nVersion=1.5\n")
	b.WriteString("Name=" + desktopEscape(e.Name) + "\n")
	if e.Comment != "" {
		b.WriteString("Comment=" + desktopEscape(e.Comment) + "\n")
	}
	b.WriteString("Exec=" + e.Exec + " %U\n")
	if e.Icon != "" {
		b.WriteString("Icon=" + desktopEscape(e.Icon) + "\n")
	}
	b.WriteString("Terminal=false\n")
	if e.Categories != "" {
		c := e.Categories
		if !strings.HasSuffix(c, ";") {
			c += ";"
		}
		b.WriteString("Categories=" + desktopEscape(c) + "\n")
	}
	if len(e.MimeTypes) > 0 {
		b.WriteString("MimeType=" + desktopEscape(strings.Join(e.MimeTypes, ";")) + ";\n")
	}
	// Startup Notification: the launcher then hands the program an
	// activation token, which lets a second launch raise the first window.
	b.WriteString("StartupNotify=true\n")
	b.WriteString("StartupWMClass=" + desktopEscape(e.WMClass) + "\n")
	for _, kv := range e.Extra {
		b.WriteString(kv[0] + "=" + desktopEscape(kv[1]) + "\n")
	}
	return b.String()
}

// iconDir returns the hicolor folder of an icon (Icon Theme Specification,
// "Directory Layout"): <W>x<H>/apps, or scalable/apps for an SVG.
func iconDir(i *IconInfo) string {
	if i.SVG {
		return "scalable/apps"
	}
	return itoa(i.Width) + "x" + itoa(i.Height) + "/apps"
}

func iconExt(i *IconInfo) string {
	if i.SVG {
		return ".svg"
	}
	return ".png"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for n > 0 {
		d = append([]byte{byte('0' + n%10)}, d...)
		n /= 10
	}
	return string(d)
}
