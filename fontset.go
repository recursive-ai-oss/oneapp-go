package oneapp

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"recursiveai.org/go/oneapp/internal/sysfont"
	"recursiveai.org/go/onerender"
)

// Fonts: a page draws with the fonts the app adds, then the packaged ones, then
// the fonts installed on the system, by family name and as a fallback for
// characters none of the others have (CSS Fonts 4, "Font matching").

// WithSystemFonts says whether installed fonts are used. On by default; off,
// text is drawn with the app's and the packaged fonts only, the same on every
// machine. ONEAPP_SYSTEM_FONTS=off in the environment does the same.
func WithSystemFonts(on bool) Option {
	return appOption(func(c *config) { c.NoSystemFonts = !on })
}

// WithSystemFontFolders reads installed fonts from these folders instead of the
// system's.
func WithSystemFontFolders(dirs ...string) Option {
	return appOption(func(c *config) { c.SystemFontFolders = append([]string(nil), dirs...) })
}

// maxAppFont bounds a font file the app supplies.
const maxAppFont = 64 << 20

func (a *App) systemFonts() *sysfont.Provider {
	if a.cfg.NoSystemFonts || strings.EqualFold(os.Getenv("ONEAPP_SYSTEM_FONTS"), "off") {
		return nil
	}
	if a.sysFonts == nil {
		a.sysFonts = sysfont.New(a.cfg.SystemFontFolders...)
	}
	return a.sysFonts
}

func readFontFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxAppFont+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxAppFont {
		return nil, errFontSize
	}
	return b, nil
}

var errFontSize = errors.New("the file is over 64 MiB")

// fonts builds the font set of one window. A font that cannot be loaded does
// not stop the app: it is named on standard error and listed by SkippedFonts.
func (w *Window) fonts() (*onerender.Fonts, error) {
	f := onerender.NewRegisteredFonts()
	var skipped []int
	skip := func(i int, err error) {
		skipped = append(skipped, i)
		fmt.Fprintf(os.Stderr, "oneapp: font %d skipped: %v\n", i, err)
	}
	for i, b := range w.spec.Fonts {
		if len(b) > maxAppFont {
			skip(i, errFontSize)
		} else if _, err := f.Add(b); err != nil {
			skip(i, err)
		}
	}
	for i, path := range w.spec.FontFiles {
		b, err := readFontFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("oneapp: font %s: %w", path, err)
		}
		if err == nil {
			_, err = f.Add(b)
		}
		if err != nil {
			skip(len(w.spec.Fonts)+i, err)
		}
	}
	w.app.skippedFonts = skipped
	w.fontSet = f
	if sys := w.app.systemFonts(); sys != nil {
		f.SetSystemFonts(sys)
		if name := sysfont.UIFont(); name != "" {
			registerFamily(f, sys, name, "system-ui", "ui-sans-serif")
		} else {
			for _, name := range []string{"Cantarell", "Noto Sans", "Ubuntu", "Segoe UI Variable", "Segoe UI", "Helvetica Neue"} {
				if registerFamily(f, sys, name, "system-ui", "ui-sans-serif") {
					break
				}
			}
		}
	}
	return f, nil
}

// registerFamily adds an installed family's files and maps the generic
// keywords to it.
func registerFamily(f *onerender.Fonts, sys *sysfont.Provider, name string, keywords ...string) bool {
	files := sys.FamilyFiles(name)
	added := false
	for _, file := range files {
		if _, err := f.Add(file.Data); err == nil {
			added = true
		}
	}
	if added {
		for _, k := range keywords {
			f.SetGeneric(k, name)
		}
	}
	return added
}

// SkippedFonts lists the fonts given to [WithFont] and [WithFontFile] that
// could not be read, by their place among them from 0. It is filled in when
// the first window opens. Call it on the UI goroutine.
func (a *App) SkippedFonts() []int { return slices.Clone(a.skippedFonts) }
