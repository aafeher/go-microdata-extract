package extractor

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestBudget checks the limit itself, and that a size near the largest int64 does not overflow.
func TestBudget(t *testing.T) {
	b := &budget{max: 5}
	if !b.addStrings("ab", "", "cde") || b.used != 5 {
		t.Errorf("5 of 5 bytes: used = %d, exceeded = %v", b.used, b.exceeded)
	}
	if b.addStrings("x") || b.addStrings() || !b.exceeded {
		t.Error("the limit is not kept")
	}

	b = &budget{max: math.MaxInt64}
	if !b.add(math.MaxInt64) || b.add(1) {
		t.Error("the size overflowed")
	}
}

// many returns n names with the given prefix.
func many(prefix string, n int) string {
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "%s%d ", prefix, i)
	}
	return sb.String()
}

// TestParse_ResultSizeLimit checks that a small document cannot have a result over the default limit.
func TestParse_ResultSizeLimit(t *testing.T) {
	text := strings.Repeat("x", 100_000)
	microformats := map[string]string{
		"items of several properties": strings.Repeat(`<div class="h-x p-a u-b dt-c e-d">`, 100),
		"many p- classes":             `<div class="h-x"><div class="` + many("p-", 1000) + `">` + text,
		"many u- classes":             `<div class="h-x"><div class="` + many("u-", 1000) + `">` + text,
		"many dt- classes":            `<div class="h-x"><div class="` + many("dt-", 1000) + `">` + text,
		"many e- classes":             `<div class="h-x"><div class="` + many("e-", 1000) + `">` + text,
		"nested e- elements":          `<div class="h-x">` + strings.Repeat(`<div class="e-a e-b">`, 400) + text,
	}
	for name, content := range microformats {
		t.Run(name, func(t *testing.T) {
			items, errs := ParseMicroformats("", content)
			if items != nil || len(errs) != 1 || !errors.Is(errs[0], ErrMaxResultSize) {
				t.Errorf("%d items, errors %v, want ErrMaxResultSize alone", len(items), errs)
			}
		})
	}

	t.Run("RDFa vocabulary", func(t *testing.T) {
		content := `<div vocab="` + text + `" typeof="T">` + strings.Repeat(`<i property="p"></i>`, 1000)
		items, errs := ParseRDFa("", content)
		if items != nil || len(errs) != 1 || !errors.Is(errs[0], ErrMaxResultSize) {
			t.Errorf("%d items, errors %v, want ErrMaxResultSize alone", len(items), errs)
		}
	})
}

// TestParse_ResultSizeExact checks what is counted: the result fits its own size, and not one byte less.
func TestParse_ResultSizeExact(t *testing.T) {
	const microformat = `<div class="h-a"><p class="p-n">four</p><div class="h-b p-x u-y"><i class="p-n">z</i></div></div>`
	// h-a, p-n, four; h-b with p-n and z, once for p-x and once for u-y
	const microformatSize = microformatItemSize + 3 + 3 + 4 + 2*(3+microformatItemSize+3+3+1)
	const rdfa = `<div vocab="v:" typeof="T" resource="r" about="a"><i property="p">x</i><i property="q" typeof="U"></i></div>`
	// v:, v:T, r, a; v:p, x; v:q with v:, v:U
	const rdfaSize = 2 + 3 + 1 + 1 + 3 + 1 + 3 + 2 + 3

	if items, errs := ParseMicroformatsLimit("", microformat, microformatSize); len(items) != 1 || errs != nil {
		t.Errorf("Microformats: %v, %v", items, errs)
	}
	if items, errs := ParseMicroformatsLimit("", microformat, microformatSize-1); items != nil || len(errs) != 1 {
		t.Errorf("Microformats over the limit: %v, %v", items, errs)
	}
	if items, errs := ParseRDFaLimit("", rdfa, rdfaSize); len(items) != 1 || errs != nil {
		t.Errorf("RDFa: %v, %v", items, errs)
	}
	if items, errs := ParseRDFaLimit("", rdfa, rdfaSize-1); items != nil || len(errs) != 1 {
		t.Errorf("RDFa over the limit: %v, %v", items, errs)
	}
}
