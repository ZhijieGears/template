package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ZhijieGears/template/bench/compare"
	"github.com/ZhijieGears/template/bench/large"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./cases/print <part>")
		os.Exit(2)
	}
	parts, err := compare.Find(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	root, err := large.Root()
	if err != nil {
		panic(err)
	}
	cs, _, err := parts[0].Cases(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"cases": cs}); err != nil {
		panic(err)
	}
}
