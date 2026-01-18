package main

import (
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run genhash.go <password>")
		os.Exit(1)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(os.Args[1]), 10)
	fmt.Println(string(hash))
}
