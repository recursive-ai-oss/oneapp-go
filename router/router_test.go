package router_test

import (
	"errors"
	"fmt"
	"testing"

	"recursiveai.org/go/oneapp/router"
)

func Example() {
	r, _ := router.New(router.Route{Name: "home", Pattern: "/"}, router.Route{Name: "item", Pattern: "/item/{id}"})
	r.Push("/item/42")
	fmt.Println(r.Current().Name, r.Current().Params["id"], r.CanGoBack())
	r.Back()
	fmt.Println(r.Current().Name, r.CanGoForward())
	// Output:
	// item 42 true
	// home true
}

func TestStack(t *testing.T) {
	r, err := router.New(router.Route{Name: "home", Pattern: "/"}, router.Route{Name: "docs", Pattern: "/docs/{path...}"})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"no-slash", "/a/../b", "//host/x", "/a/%2e%2e", "/a b"} {
		if _, err := r.Push(bad); !errors.Is(err, router.ErrURL) {
			t.Errorf("Push(%q) = %v, want ErrURL", bad, err)
		}
	}
	if moved, _ := r.Push("/"); moved {
		t.Error("pushing the current URL moved")
	}
	r.Push("/docs/a/b?x=1")
	if e := r.Current(); e.Name != "docs" || e.Params["path"] != "a/b" || e.Query.Get("x") != "1" {
		t.Fatalf("entry %+v", e)
	}
	first := r.Stack()[0].ID
	r.Push("/nowhere")
	if r.Current().Name != "" || len(r.Stack()) != 3 {
		t.Fatalf("stack %+v", r.Stack())
	}
	if !r.GoTo(first) || len(r.ForwardEntries()) != 2 || !r.Forward() || r.Current().Name != "docs" {
		t.Fatalf("after goto and forward: %+v", r.Current())
	}
}

func TestPathOf(t *testing.T) {
	for link, want := range map[string]string{
		"notes:/item/9":              "/item/9",
		"notes://item/7?a=b":         "/item/7?a=b",
		"https://example.com/a/b#c":  "/a/b",
		"mailto:someone":             "/someone",
		"no scheme here":             "",
		"https://example.com/a/../b": "",
	} {
		got, ok := router.PathOf(link)
		if !ok {
			got = ""
		}
		if got != want {
			t.Errorf("PathOf(%q) = %q, want %q", link, got, want)
		}
	}
}

func FuzzPathOf(f *testing.F) {
	f.Add("notes:/item/9")
	f.Add("/a?b=%zz")
	f.Fuzz(func(t *testing.T, s string) {
		r, err := router.New(router.Route{Name: "a", Pattern: "/a/{b}/{c...}"})
		if err != nil {
			t.Fatal(err)
		}
		if p, ok := router.PathOf(s); ok && !router.Valid(p) {
			t.Fatalf("PathOf(%q) = %q is not valid", s, p)
		}
		r.Open(s)
		r.Push(s)
	})
}

func BenchmarkPushBack(b *testing.B) {
	r, err := router.New(router.Route{Name: "home", Pattern: "/"}, router.Route{Name: "item", Pattern: "/item/{id}"})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if ok, _ := r.Push("/item/1"); !ok || !r.Back() {
			b.Fatal("did not move")
		}
	}
}

func ExampleRouter_URL() {
	r, _ := router.New(router.Route{Name: "item", Pattern: "/item/{id}"}, router.Route{Name: "docs", Pattern: "/docs/{path...}"})
	a, _ := r.URL("item", "id", "a b")
	b, _ := r.URL("docs", "path", "x/y")
	_, err := r.URL("item")
	fmt.Println(a, b, err != nil)
	// Output: /item/a%20b /docs/x/y true
}
