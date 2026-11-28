package main

import (
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
	"os"
)

func main() {
	fmt.Fprint(os.Stderr, "Operator password (12–72 characters): ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Could not read password")
		os.Exit(1)
	}
	if len(password) < 12 || len(password) > 72 {
		fmt.Fprintln(os.Stderr, "Use 12 to 72 bytes")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Could not hash password")
		os.Exit(1)
	}
	fmt.Println(string(hash))
}
