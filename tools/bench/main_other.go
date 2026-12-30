//go:build !windows

// bench measures carrier-demo in a pseudo console; it exists for Windows only.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "bench runs on Windows only")
	os.Exit(1)
}
