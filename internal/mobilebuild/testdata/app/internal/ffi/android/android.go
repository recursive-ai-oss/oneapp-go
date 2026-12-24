// Package android has the loader's symbol names and nothing else.
package android

import "fmt"

var (
	cimp_dlopen         uintptr
	cimp_dlsym          uintptr
	cimp_pthread_create uintptr
	cimp_environ        uintptr
)

//go:noinline
func cexp_ANativeActivity_onCreate() {}

// Keep references the symbols so the linker keeps them.
func Keep() {
	cexp_ANativeActivity_onCreate()
	fmt.Println(cimp_dlopen, cimp_dlsym, cimp_pthread_create, cimp_environ)
}
