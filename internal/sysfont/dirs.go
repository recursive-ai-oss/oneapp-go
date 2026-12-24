package sysfont

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// platformDirs lists the folders installed fonts live in.
func platformDirs() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return []string{filepath.Join(os.Getenv("WINDIR"), "Fonts"), filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\Windows\Fonts`)}
	case "darwin":
		return []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library/Fonts")}
	case "android":
		return []string{"/system/fonts", "/product/fonts"}
	}
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" || !filepath.IsAbs(d) {
			return
		}
		d = filepath.Clean(d)
		// A folder inside one already listed is walked with it.
		for p := d; ; p = filepath.Dir(p) {
			if seen[p] {
				return
			}
			if p == filepath.Dir(p) {
				break
			}
		}
		seen[d] = true
		out = append(out, d)
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" && home != "" {
		data = filepath.Join(home, ".local/share")
	}
	if f, err := os.Open("/etc/fonts/fonts.conf"); err == nil {
		for _, d := range confDirs(f, home, data) {
			add(d)
		}
		f.Close()
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	for _, d := range append([]string{data}, filepath.SplitList(dirs)...) {
		if d != "" {
			add(filepath.Join(d, "fonts"))
		}
	}
	if home != "" {
		add(filepath.Join(home, ".fonts"))
	}
	return out
}

// confDirs returns the dir elements of a fontconfig configuration file, read
// as data (fonts.conf(5), "<dir>").
func confDirs(r io.Reader, home, data string) []string {
	d := xml.NewDecoder(io.LimitReader(r, 1<<20))
	d.Strict = false
	var out []string
	for len(out) < 256 {
		tok, err := d.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "dir" {
			continue
		}
		var path string
		if d.DecodeElement(&path, &start) != nil {
			break
		}
		path = strings.TrimSpace(path)
		for _, a := range start.Attr {
			if a.Name.Local == "prefix" && a.Value == "xdg" && data != "" {
				path = filepath.Join(data, path)
			}
		}
		if rest, ok := strings.CutPrefix(path, "~"); ok && home != "" {
			path = filepath.Join(home, rest)
		}
		out = append(out, path)
	}
	return out
}

// preferred returns the families to try for a character, the platform's own
// first.
func preferred(goos string, r rune, lang string) []string {
	pick := func(windows, darwin, other []string) []string {
		switch goos {
		case "windows":
			return windows
		case "darwin", "ios":
			return darwin
		}
		return other
	}
	noto := func(windows, darwin, script string) []string {
		return pick([]string{windows}, []string{darwin}, []string{"Noto Sans " + script, "Lohit " + script, "DejaVu Sans"})
	}
	switch {
	case unicode.In(r, unicode.Hiragana, unicode.Katakana):
		lang = "ja"
	case unicode.Is(unicode.Hangul, r):
		lang = "ko"
	}
	l := strings.ToLower(lang)
	switch {
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo) || r >= 0x3000 && r < 0x3040 || r >= 0xff00 && r < 0xfff0:
		switch {
		case strings.HasPrefix(l, "ja"):
			return pick([]string{"Yu Gothic UI", "Yu Gothic", "Meiryo"}, []string{"Hiragino Sans"}, []string{"Noto Sans CJK JP", "IPAexGothic", "IPAGothic", "Droid Sans Fallback"})
		case strings.HasPrefix(l, "ko"):
			return pick([]string{"Malgun Gothic"}, []string{"Apple SD Gothic Neo"}, []string{"Noto Sans CJK KR", "NanumGothic", "Droid Sans Fallback"})
		case strings.HasPrefix(l, "zh-hk"):
			return pick([]string{"Microsoft JhengHei"}, []string{"PingFang HK"}, []string{"Noto Sans CJK HK", "Noto Sans CJK TC", "Droid Sans Fallback"})
		case strings.HasPrefix(l, "zh-hant"), strings.HasPrefix(l, "zh-tw"):
			return pick([]string{"Microsoft JhengHei"}, []string{"PingFang TC"}, []string{"Noto Sans CJK TC", "Droid Sans Fallback"})
		}
		return pick([]string{"Microsoft YaHei"}, []string{"PingFang SC"}, []string{"Noto Sans CJK SC", "WenQuanYi Zen Hei", "WenQuanYi Micro Hei", "Droid Sans Fallback"})
	case unicode.Is(unicode.Arabic, r):
		return noto("Segoe UI", "Geeza Pro", "Arabic")
	case unicode.Is(unicode.Hebrew, r):
		return noto("Segoe UI", "Arial Hebrew", "Hebrew")
	case unicode.Is(unicode.Thai, r):
		return noto("Leelawadee UI", "Thonburi", "Thai")
	case unicode.Is(unicode.Lao, r):
		return noto("Leelawadee UI", "Lao Sangam MN", "Lao")
	case unicode.Is(unicode.Khmer, r):
		return noto("Leelawadee UI", "Khmer Sangam MN", "Khmer")
	case unicode.Is(unicode.Myanmar, r):
		return noto("Leelawadee UI", "Myanmar Sangam MN", "Myanmar")
	case unicode.Is(unicode.Georgian, r):
		return noto("Sylfaen", "Kefa", "Georgian")
	case unicode.Is(unicode.Armenian, r):
		return noto("Sylfaen", "Mshtakan", "Armenian")
	case unicode.Is(unicode.Ethiopic, r):
		return noto("Nyala", "Kefa", "Ethiopic")
	}
	for name, table := range map[string]*unicode.RangeTable{"Devanagari": unicode.Devanagari, "Bengali": unicode.Bengali,
		"Tamil": unicode.Tamil, "Telugu": unicode.Telugu, "Kannada": unicode.Kannada, "Malayalam": unicode.Malayalam,
		"Gujarati": unicode.Gujarati, "Gurmukhi": unicode.Gurmukhi, "Oriya": unicode.Oriya, "Sinhala": unicode.Sinhala} {
		if unicode.Is(table, r) {
			return noto("Nirmala UI", name+" Sangam MN", name)
		}
	}
	return pick([]string{"Segoe UI Symbol", "Cambria Math"}, []string{"Apple Symbols", "STIX Two Math"},
		[]string{"Noto Sans Symbols", "Noto Sans Symbols2", "DejaVu Sans", "STIX Two Math"})
}

// rangeBit returns the OS/2 ulUnicodeRange bit of a character's block, or -1
// when the block is not one of those listed here.
func rangeBit(r rune) int {
	for _, b := range []struct {
		lo, hi rune
		bit    int
	}{
		{0x0370, 0x03ff, 7}, {0x0400, 0x052f, 9}, {0x0530, 0x058f, 10}, {0x0590, 0x05ff, 11}, {0x0600, 0x06ff, 13},
		{0x0900, 0x097f, 15}, {0x0980, 0x09ff, 16}, {0x0b80, 0x0bff, 20}, {0x0e00, 0x0e7f, 24}, {0x0e80, 0x0eff, 25},
		{0x10a0, 0x10ff, 26}, {0x1200, 0x137f, 75}, {0x3040, 0x309f, 49}, {0x30a0, 0x30ff, 50}, {0x4e00, 0x9fff, 59}, {0xac00, 0xd7af, 56},
	} {
		if r >= b.lo && r <= b.hi {
			return b.bit
		}
	}
	return -1
}

// UIFont returns the family the desktop uses for its interface, read from the
// desktop's settings files, or "" when none says.
func UIFont() string {
	conf := os.Getenv("XDG_CONFIG_HOME")
	if conf == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		conf = filepath.Join(home, ".config")
	}
	read := func(path, key string) string {
		f, err := os.Open(path)
		if err != nil {
			return ""
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 1<<20))
		if err != nil {
			return ""
		}
		for _, line := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(k) == key {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	// KDE: font=Family,size,…
	if v := read(filepath.Join(conf, "kdeglobals"), "font"); v != "" {
		name, _, _ := strings.Cut(v, ",")
		return name
	}
	// GTK: gtk-font-name=Family size
	if v := read(filepath.Join(conf, "gtk-3.0", "settings.ini"), "gtk-font-name"); v != "" {
		if i := strings.LastIndexAny(v, " ,"); i > 0 {
			return strings.TrimRight(v[:i], " ,")
		}
		return v
	}
	return ""
}
