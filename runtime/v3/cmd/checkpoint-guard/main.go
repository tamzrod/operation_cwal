// Command checkpoint-guard validates a private Git snapshot materialized by publication.py.
package main

import (
	"fmt"
	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) != 5 {
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[2])
	if err != nil {
		os.Exit(2)
	}
	data, err := v3.LearningPublication(os.Args[1], n, os.Args[3], os.Args[4])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err = os.Stdout.Write(data); err != nil {
		os.Exit(1)
	}
}
