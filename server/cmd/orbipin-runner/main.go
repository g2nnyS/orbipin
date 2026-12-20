// orbipin-runner is the only file in the read-only gVisor root filesystem.
package main

import (
	"os"

	"github.com/orbipin/orbipin/server/internal/runtime"
)

func main() {
	if err := runtime.RunOnce(os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
