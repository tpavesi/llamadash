package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

const maxContainer = 128 // bytes of LLAMADASH_CONTAINER

// containerArgs checks the llama-server container's name against Docker's own
// rule ([a-zA-Z0-9][a-zA-Z0-9_.-]*), so it is safe to show and to compare. A
// leading "/", as docker inspect prints it, is dropped. It returns -1 when the
// name is fine, else the exit code.
func containerArgs(o *options, stderr io.Writer) (int, error) {
	o.container = strings.TrimPrefix(strings.TrimSpace(o.container), "/")
	if o.container == "" || validContainer(o.container) {
		return -1, nil
	}
	fmt.Fprintf(stderr, "llamadash: --container (LLAMADASH_CONTAINER) must be a Docker container name: letters, digits, '_', '.' and '-', starting with a letter or digit, at most %d bytes\n", maxContainer)
	return 2, errors.New("bad container name")
}

func validContainer(s string) bool {
	if len(s) > maxContainer {
		return false
	}
	for i, r := range s {
		alnum := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !alnum && (i == 0 || (r != '_' && r != '.' && r != '-')) {
			return false
		}
	}
	return true
}
