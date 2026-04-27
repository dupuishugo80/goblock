// clean removes build artefacts (bin/, tmp/) cross-platform without
// shelling out to bash or rm.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

func main() {
	for _, target := range []string{"bin", "tmp"} {
		if err := os.RemoveAll(target); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			fmt.Fprintf(os.Stderr, "remove %s: %v\n", target, err)
			os.Exit(1)
		}
	}
}
