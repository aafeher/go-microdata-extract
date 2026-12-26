package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// fuzzBaseURL is the URL fuzzed documents are treated as having been fetched from.
const fuzzBaseURL = "https://example.com/dir/page.html"

// fuzzMaxLen bounds the size of a fuzzed document, to keep the runs many rather than long.
const fuzzMaxLen = 64 << 10

// fuzzMaxResultSize is the limit on the results that can outgrow their document.
const fuzzMaxResultSize = 1 << 20

// addFixtureSeeds adds the fixtures in test/ that match pattern to the corpus, so
// that the fuzzer has documents of the format to start from.
func addFixtureSeeds(f *testing.F, pattern string) {
	f.Helper()

	paths, err := filepath.Glob(filepath.Join("..", "test", pattern))
	if err != nil {
		f.Fatal(err)
	}
	if len(paths) == 0 {
		f.Fatalf("no fixture matches %s", pattern)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(data))
	}
}

// fuzzParser checks what holds for every parser and every document: it does not
// panic, it returns the same for the same document, and it returns no result
// together with an error of the HTML parser.
func fuzzParser[T any](t *testing.T, parse func(string, string) (T, []error), content string) T {
	t.Helper()
	if len(content) > fuzzMaxLen {
		t.Skip("document too long")
	}

	result, errs := parse(fuzzBaseURL, content)
	again, errsAgain := parse(fuzzBaseURL, content)
	if !reflect.DeepEqual(result, again) || len(errs) != len(errsAgain) {
		t.Errorf("two calls differ:\n%+v %v\n%+v %v", result, errs, again, errsAgain)
	}
	for _, err := range errs {
		if err == nil {
			t.Error("nil error in the list of errors")
		}
	}

	return result
}

// assertEncodable checks that a result can be encoded as JSON.
func assertEncodable(t *testing.T, result any) {
	t.Helper()
	if _, err := json.Marshal(result); err != nil {
		t.Errorf("result cannot be encoded as JSON: %v", err)
	}
}

func FuzzParseOpenGraph(f *testing.F) {
	addFixtureSeeds(f, "*opengraph*.html")
	f.Fuzz(func(t *testing.T, content string) {
		assertEncodable(t, fuzzParser(t, ParseOpenGraph, content))
	})
}

func FuzzParseXCards(f *testing.F) {
	addFixtureSeeds(f, "*xcards*.html")
	f.Fuzz(func(t *testing.T, content string) {
		assertEncodable(t, fuzzParser(t, ParseXCards, content))
	})
}

// FuzzMetaProperties passes on any property with any content, in any order, to the
// two parsers that read them. The fuzzer gets to the properties sooner this way than
// by changing a whole document. A line of the input is a property and its content.
func FuzzMetaProperties(f *testing.F) {
	f.Add("og:image https://example.com/a.png\nog:image:width 100\nog:image:alt x")
	f.Add("og:image:width 100")
	f.Add("og:video:type x\nog:audio:type x\ntwitter:image:alt x\ntwitter:video:width 1\ntwitter:audio:type x")
	f.Add("music:song https://example.com/a\nmusic:song:disc 1\nmusic:song:track 2")
	f.Add("music:song:disc 1")
	f.Add("music:song:track 1")
	f.Add("video:actor https://example.com/a\nvideo:actor:role x")
	f.Add("video:actor:role x")
	f.Add("article:published_time 2024-01-01T00:00:00+24:00")
	f.Add("article:published_time 2024-01-01T00:04:00+20:00")
	f.Add("book:release_date 2024-01-01\nprofile:gender x\nvideo:release_date 2024-01-01T00:00:00Z")
	f.Fuzz(func(t *testing.T, input string) {
		var sb strings.Builder
		for line := range strings.Lines(input) {
			property, content, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
			property, content = html.EscapeString(property), html.EscapeString(content)
			sb.WriteString(`<meta property="` + property + `" name="` + property + `" content="` + content + `">`)
		}
		assertEncodable(t, fuzzParser(t, ParseOpenGraph, sb.String()))
		assertEncodable(t, fuzzParser(t, ParseXCards, sb.String()))
	})
}

func FuzzParseJSONLD(f *testing.F) {
	addFixtureSeeds(f, "*ldjson*.html")
	f.Add(`<script type="application/ld+json">[null,{"@id":"a","url":["b",{"url":"c"}]}]</script>`)
	f.Fuzz(func(t *testing.T, content string) {
		assertEncodable(t, fuzzParser(t, ParseJSONLD, content))
	})
}

func FuzzParseW3CMicrodata(f *testing.F) {
	addFixtureSeeds(f, "*w3cmicrodata*.html")
	f.Fuzz(func(t *testing.T, content string) {
		assertEncodable(t, fuzzParser(t, ParseW3CMicrodata, content))
	})
}

func FuzzParseRDFa(f *testing.F) {
	addFixtureSeeds(f, "*rdfa*.html")
	f.Fuzz(func(t *testing.T, content string) {
		assertEncodable(t, fuzzParser(t, func(URL, content string) ([]RDFaItem, []error) {
			return ParseRDFaLimit(URL, content, fuzzMaxResultSize)
		}, content))
	})
}

func FuzzParseDublinCore(f *testing.F) {
	addFixtureSeeds(f, "*dublincore*.html")
	f.Fuzz(func(t *testing.T, content string) {
		item := fuzzParser(t, ParseDublinCore, content)
		if item == nil {
			return
		}
		if len(item.Properties) == 0 {
			t.Error("item without properties")
		}
		for name := range item.Properties {
			if dcProperty(name) == "" {
				t.Errorf("%q is no Dublin Core property", name)
			}
		}
		assertEncodable(t, item)
	})
}

func FuzzParseMicroformats(f *testing.F) {
	addFixtureSeeds(f, "*microformats*.html")
	f.Fuzz(func(t *testing.T, content string) {
		items := fuzzParser(t, func(URL, content string) ([]MicroformatItem, []error) {
			return ParseMicroformatsLimit(URL, content, fuzzMaxResultSize)
		}, content)
		for _, item := range items {
			if len(item.Type) == 0 {
				t.Error("item without a type")
			}
		}
		assertEncodable(t, items)
	})
}

func FuzzParseTimeSafely(f *testing.F) {
	for _, s := range []string{"2024-01-01", "2024-01-01T00:00:00", "2024-01-01T00:00:00Z", "2024-01-01T00:00:00+0200", "2024-01-01T00:00:00+24:00", "x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		assertEncodable(t, parseTimeSafely(s))
	})
}

func FuzzResolveURL(f *testing.F) {
	for _, ref := range []string{"", "a", "/a", "../a", "?q", "#f", "//host/a", "https://example.org/a", "javascript:x", "%zz", "http://[::1"} {
		f.Add(fuzzBaseURL, ref)
	}
	f.Add("", "a")
	f.Add("%zz", "a")
	f.Fuzz(func(t *testing.T, base, ref string) {
		got := resolveURL(base, ref)
		if (ref == "" || base == "") && got != ref {
			t.Errorf("resolveURL(%q, %q) = %q, want the reference as it is", base, ref, got)
		}
	})
}
