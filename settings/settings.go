// Package settings keeps typed, per-user settings in a JSON file where the
// system expects them, tells the app when they change, and never leaves a torn
// file behind.
//
//	type Prefs struct{ Accent string }
//
//	s, err := settings.OpenApp("org.example.notes", Prefs{Accent: "blue"})
//	if err != nil {
//		log.Print(err) // the store holds the defaults and works
//	}
//	s.OnChange(func(p Prefs) { apply(p.Accent) })
//	err = s.Update(func(p *Prefs) { p.Accent = "violet" })
//
// An app has up to three folders of its own. Settings, which a person could
// edit or carry to another machine, go in [Dir]; this is what [OpenApp] uses.
// Documents and databases the app cannot make again go in [DataDir]. Logs,
// crash reports and other state of this machine go in the app's StateDir
// (package oneapp).
//
// Do not keep secrets here; use the system's secret store.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/listen"
	"reflect"
	"strings"
	"sync"
)

// ErrTooLarge is matched by the error for a settings file over 4 MiB.
var ErrTooLarge = errors.New("settings: the file is over 4 MiB")

const maxSize = 4 << 20

// Dir returns the folder for the app's settings: under XDG_CONFIG_HOME (or
// ~/.config) on Linux, %AppData% on Windows and Application Support on macOS.
// Characters of id that are not plain name characters are replaced.
func Dir(id string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("settings: %w", err)
	}
	name := strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, id)
	if name == "" || name == "." || name == ".." {
		name = "app"
	}
	return filepath.Join(base, name), nil
}

// Storage keeps named documents somewhere other than a folder, such as a web
// page's local storage (browser.LocalStorage).
type Storage interface {
	// Read returns the document, or an error matching fs.ErrNotExist when
	// there is none.
	Read(name string) ([]byte, error)
	// Write replaces the document. A failed write leaves the old one.
	Write(name string, data []byte) error
}

// fileName is the document a Store keeps.
const fileName = "settings.json"

// Store holds one document of settings. It is safe for concurrent use.
type Store[T any] struct {
	mu      sync.Mutex
	path    string
	storage Storage // nil for a folder
	def     T
	value   T
	subs    listen.List[func(T)]
}

// Open reads dir/settings.json over a copy of def, so fields an older file
// lacks keep their defaults. It always returns a usable store, also with an
// error: a missing file gives def and no error, and an unreadable or malformed
// one gives def and says why. A file that is not valid JSON is first copied to
// settings.json.bad, so the next write does not lose it.
func Open[T any](dir string, def T) (*Store[T], error) {
	s := &Store[T]{path: filepath.Join(dir, fileName), def: def}
	return s, s.load()
}

// OpenApp is [Open] in the app's settings folder, [Dir] of id. When the system
// names no such folder, the store holds def, keeps it in memory only and the
// error says why.
func OpenApp[T any](id string, def T) (*Store[T], error) {
	dir, err := Dir(id)
	if err != nil {
		s, _ := OpenStorage(&Memory{}, def)
		return s, err
	}
	return Open(dir, def)
}

// OpenStorage is [Open] over a [Storage]: it reads the document
// "settings.json" there, with the same defaults and fallbacks.
func OpenStorage[T any](st Storage, def T) (*Store[T], error) {
	s := &Store[T]{storage: st, def: def}
	return s, s.load()
}

// Path returns the file the store keeps, empty for one over a [Storage].
func (s *Store[T]) Path() string { return s.path }

// Value returns the current settings.
func (s *Store[T]) Value() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}

// Reload reads the file again, and calls the OnChange functions when what it
// holds differs from the current value. Its error is that of [Open].
func (s *Store[T]) Reload() error {
	old := s.Value()
	err := s.load()
	v := s.Value()
	if !reflect.DeepEqual(old, v) {
		for f := range s.subs.All() {
			f(v)
		}
	}
	return err
}

func (s *Store[T]) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = clone(s.def)
	data, err := s.read()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	switch {
	case err != nil:
		return fmt.Errorf("settings: %w", err)
	case len(data) > maxSize:
		return ErrTooLarge
	default:
		v := clone(s.def)
		if err := json.Unmarshal(data, &v); err != nil {
			if !json.Valid(data) {
				if s.storage != nil {
					s.storage.Write(fileName+".bad", data)
				} else {
					os.WriteFile(s.path+".bad", data, 0o600)
				}
			}
			return fmt.Errorf("settings: %w", err)
		}
		s.value = v
	}
	return nil
}

// read returns the document, at most one byte over the limit.
func (s *Store[T]) read() ([]byte, error) {
	if s.storage != nil {
		return s.storage.Read(fileName)
	}
	f, err := os.Open(s.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxSize+1))
}

// clone copies v through JSON, so maps and slices of the defaults are never
// shared with a value the app changes.
func clone[T any](v T) T {
	var out T
	if b, err := json.Marshal(v); err == nil && json.Unmarshal(b, &out) == nil {
		return out
	}
	return v
}

// OnChange registers fn to run after a change, on the goroutine that made it.
// The returned function removes it.
func (s *Store[T]) OnChange(fn func(T)) (remove func()) {
	return s.subs.Add(fn)
}

// Update changes a copy of the value and saves it.
func (s *Store[T]) Update(change func(*T)) error {
	v := clone(s.Value())
	change(&v)
	return s.Set(v)
}

// Set replaces the value, saves it and calls the OnChange functions. A value
// equal to the current one does nothing. When saving fails the new value is
// kept in memory (the next good save writes it) and the error is returned.
func (s *Store[T]) Set(v T) error {
	s.mu.Lock()
	if reflect.DeepEqual(v, s.value) {
		s.mu.Unlock()
		return nil
	}
	s.value = v
	err := s.save(v)
	s.mu.Unlock()
	for f := range s.subs.All() {
		f(v)
	}
	return err
}

func (s *Store[T]) save(v T) error {
	if s.storage == nil {
		return save(s.path, v)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if len(data) > maxSize {
		return ErrTooLarge
	}
	if err := s.storage.Write(fileName, data); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

// save writes a new file beside the old one, flushes it and renames it over,
// so a crash or a full disk leaves the old file whole.
func save(path string, v any) (err error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if len(data) > maxSize {
		return ErrTooLarge
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	f, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
			err = fmt.Errorf("settings: %w", err)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
