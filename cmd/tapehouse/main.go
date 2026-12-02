package main

import (
	"fmt"
	"os"

	sk "github.com/heshiming/statementkit/bindings/go"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("statementkit lib:", sk.Version())
		return
	}
	fmt.Fprintln(os.Stderr, "usage: tapehouse version | serve")
	os.Exit(2)
}
