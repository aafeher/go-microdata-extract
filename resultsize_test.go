package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestExtractor_MaxResultSize(t *testing.T) {
	e := New()
	if got := e.GetMaxResultSize(); got != 50*1024*1024 {
		t.Errorf("default = %d, want 50 MB", got)
	}
	if got := e.SetMaxResultSize(7).GetMaxResultSize(); got != 7 {
		t.Errorf("GetMaxResultSize() = %d, want 7", got)
	}
}

// TestExtractor_Extract_MaxResultSize checks for each syntax that a result over the limit is left out and reported,
// and that the results of the others are kept.
func TestExtractor_Extract_MaxResultSize(t *testing.T) {
	long := strings.Repeat("x", 1000)
	documents := map[Syntax]string{
		SyntaxOpenGraph:    `<meta property="article:tag" content="` + long + `"><meta property="article:published_time" content="2024-01-01">`,
		SyntaxXCards:       `<meta name="twitter:title" content="` + long + `">`,
		SyntaxJSONLD:       `<script type="application/ld+json">{"a":[1,true,null,{"b":"` + long + `"}]}</script>`,
		SyntaxMicrodata:    `<div itemscope><i itemprop="a">` + long + `</i></div>`,
		SyntaxRDFa:         `<div typeof="T"><i property="a">` + long + `</i></div>`,
		SyntaxDublinCore:   `<meta name="dc.title" content="` + long + `">`,
		SyntaxMicroformats: `<div class="h-x"><i class="p-a">` + long + `</i></div>`,
	}
	for _, syntax := range DefaultSyntaxes() {
		t.Run(string(syntax), func(t *testing.T) {
			content := documents[syntax]
			e := New().SetSyntaxes([]Syntax{syntax})

			if _, err := e.Extract(context.Background(), "https://example.com", &content); err != nil {
				t.Fatal(err)
			}
			if len(e.GetErrors()) != 0 || e.GetExtracted()[syntax] == nil {
				t.Errorf("within the limit: %v, errors %v", e.GetExtracted(), e.GetErrors())
			}

			if _, err := e.SetMaxResultSize(900).Extract(context.Background(), "https://example.com", &content); err != nil {
				t.Fatal(err)
			}
			var pe *ParseError
			errs := e.GetErrors()
			if len(errs) != 1 || !errors.Is(errs[0], ErrMaxResultSize) || !errors.As(errs[0], &pe) || pe.Syntax != syntax {
				t.Errorf("over the limit: errors %v", errs)
			}
			if got, want := string(e.GetExtractedJSON()), "{\n  \""+string(syntax)+"\": null\n}"; got != want {
				t.Errorf("over the limit: %s, want %s", got, want)
			}
		})
	}

	t.Run("others are kept", func(t *testing.T) {
		content := documents[SyntaxDublinCore] + `<div class="h-x"><i class="p-a">a</i></div>`
		e, err := New().SetMaxResultSize(900).Extract(context.Background(), "https://example.com", &content)
		if err != nil {
			t.Fatal(err)
		}
		if len(e.GetErrors()) != 1 || e.GetExtracted()[SyntaxMicroformats] == nil {
			t.Errorf("results %v, errors %v", e.GetExtracted(), e.GetErrors())
		}
	})
}

// TestFitsSize_Collections checks that a collection is given up at any of its entries.
func TestFitsSize_Collections(t *testing.T) {
	for _, v := range []any{"abc", []string{"ab", "c"}, map[string]any{"abc": 1}, map[string]any{"a": "bc"}, struct{ A, B string }{"ab", "c"}} {
		if !fitsSize(v, 3) || fitsSize(v, 2) {
			t.Errorf("%v is not measured as 3 bytes", v)
		}
	}
	if !fitsSize(nil, 0) {
		t.Error("nil is measured as more than nothing")
	}
}

// TestExtractor_GetExtractedJSON_DeepNesting checks that the indentation of a document nested deeply is left out: it
// made 200 MB of 20 KB.
func TestExtractor_GetExtractedJSON_DeepNesting(t *testing.T) {
	content := `<script type="application/ld+json">{"a":` + strings.Repeat("[", 9900) + strings.Repeat("]", 9900) + `}</script>`
	e, err := New().SetSyntaxes([]Syntax{SyntaxJSONLD}).Extract(context.Background(), "https://example.com", &content)
	if err != nil {
		t.Fatal(err)
	}
	got := e.GetExtractedJSON()
	if len(got) < 19_800 || len(got) > 21_000 || len(e.GetErrors()) != 0 {
		t.Errorf("%d bytes of JSON, errors %v", len(got), e.GetErrors())
	}
}

// FuzzIndentJSON checks that the indentation is that of json.Indent, and that a limit leaves the JSON as it is.
func FuzzIndentJSON(f *testing.F) {
	for _, s := range []string{`null`, `{}`, `[]`, `[[],{}]`, `{"a":[1,2,{"b":"x,:{}[]\"\\"}],"c":null}`, `""`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		var compact, want bytes.Buffer
		if len(s) > 4096 || json.Compact(&compact, []byte(s)) != nil {
			t.Skip()
		}
		if err := json.Indent(&want, compact.Bytes(), "", "  "); err != nil {
			t.Fatal(err)
		}
		if got := indentJSON(compact.Bytes(), 1<<30); !bytes.Equal(got, want.Bytes()) {
			t.Errorf("indentJSON(%s) = %s, want %s", compact.Bytes(), got, want.Bytes())
		}
		if got := indentJSON(compact.Bytes(), 0); !json.Valid(got) || bytes.ContainsRune(got, '\n') {
			t.Errorf("indentJSON(%s) with no room = %s", compact.Bytes(), got)
		}
	})
}
