package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/aafeher/go-microdata-extract"
)

func main() {
	// Each item is the value of two properties of the one around it, so the result doubles with each level.
	content := `<meta property="og:title" content="Test Page">` +
		strings.Repeat(`<div class="h-item p-first p-second">`, 30)
	fmt.Printf("size of the document: %d bytes\n", len(content))

	em, err := extract.New().
		SetSyntaxes([]extract.Syntax{extract.SyntaxOpenGraph, extract.SyntaxMicroformats}).
		SetMaxResultSize(1*1024*1024). // 1 MB
		Extract(context.Background(), "https://example.com", &content)
	if err != nil {
		log.Fatalf("unexpected error: %v", err)
	}

	// The syntax whose result is over the limit has an error in place of a result.
	for _, parseErr := range em.GetErrors() {
		if errors.Is(parseErr, extract.ErrMaxResultSize) {
			fmt.Printf("over the limit (as expected): %v\n", parseErr)
		}
	}

	// The other one is extracted.
	fmt.Printf("extracted JSON:\n%s\n", em.GetExtractedJSON())
}
