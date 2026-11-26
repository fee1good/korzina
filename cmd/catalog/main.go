package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"os"
)

func main() {
	rawDir := flag.String("raw", "data/raw", "directory with raw price snapshots")
	out := flag.String("out", "data/catalog.json", "output catalog path")
	flag.Parse()

	if err := run(*rawDir, *out); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

func run(rawDir, out string) error {
	c, missing, err := build(rawDir)
	if err != nil {
		return err
	}
	for _, cat := range missing {
		fmt.Fprintf(os.Stderr, "no items for %s\n", cat)
	}
	if err := c.Validate(); err != nil {
		return fmt.Errorf("validate catalog: %w", err)
	}
	data, err := json.Marshal(c, jsontext.WithIndent(" "))
	if err != nil {
		return fmt.Errorf("encode catalog: %w", err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return fmt.Errorf("write catalog: %w", err)
	}
	capped := 0
	cats := make(map[string]bool)
	for _, it := range c.Items {
		cats[it.Category] = true
		if it.Capped {
			capped++
		}
	}
	fmt.Printf("%d items, %d categories, %d capped -> %s\n",
		len(c.Items), len(cats), capped, out)
	return nil
}
