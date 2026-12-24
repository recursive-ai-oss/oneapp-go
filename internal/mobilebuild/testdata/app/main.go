// Command app stands for a program that links an Android loader: it has the
// symbols the build tool looks for, under a package path ending the same way.
package main

import "recursiveai.org/go/oneapp/internal/mobilebuild/testdata/app/internal/ffi/android"

func main() { android.Keep() }
