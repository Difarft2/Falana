package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"fala/core/internal/security"
)

func main() {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 513))
	if err != nil {
		fail("read PIN from standard input")
	}
	if len(raw) > 512 {
		fail("PIN input is too large")
	}

	pin := strings.TrimSuffix(string(raw), "\n")
	pin = strings.TrimSuffix(pin, "\r")
	if strings.ContainsAny(pin, "\r\n") {
		fail("provide exactly one PIN line")
	}

	hash, err := security.HashPIN(pin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot hash PIN:", err)
		os.Exit(1)
	}
	if _, err := fmt.Fprintln(os.Stdout, hash); err != nil {
		fail("write PIN hash")
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
