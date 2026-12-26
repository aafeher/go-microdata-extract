package extract_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/aafeher/go-microdata-extract"
	extractor "github.com/aafeher/go-microdata-extract/extractors"
)

// Content that is handed to the call is parsed as the document at the URL, without
// being fetched. With nil in its place, the document is fetched, see the example of
// Extract.
func Example() {
	content := `<html><head>
<meta property="og:title" content="An article">
<meta property="og:url" content="/article">
</head></html>`

	e, err := extract.New().Extract(context.Background(), "https://example.com/", &content)
	if err != nil {
		log.Fatal(err)
	}

	if og, ok := e.GetExtracted()[extract.SyntaxOpenGraph].(*extractor.OpenGraph); ok {
		fmt.Println(og.Title)
		fmt.Println(og.URL)
	}
	// Output:
	// An article
	// https://example.com/article
}

// The Set methods return the instance, so they can be chained.
func ExampleNew() {
	e := extract.New().
		SetSyntaxes([]extract.Syntax{extract.SyntaxOpenGraph, extract.SyntaxJSONLD}).
		SetUserAgent("my-crawler/1.0").
		SetFetchTimeout(10)

	fmt.Println(e.GetSyntaxes())
	fmt.Println(e.GetUserAgent())
	fmt.Println(e.GetFetchTimeout())
	fmt.Println(e.GetMaxBodySize())
	// Output:
	// [opengraph json-ld]
	// my-crawler/1.0
	// 10
	// 10485760
}

// The list is a copy: changing it does not change the default of New.
func ExampleDefaultSyntaxes() {
	for _, syntax := range extract.DefaultSyntaxes() {
		fmt.Println(syntax)
	}
	// Output:
	// opengraph
	// xcards
	// json-ld
	// microdata
	// rdfa
	// dublincore
	// microformats
}

// The page is fetched when no content is given. It is served by a local test server here.
func ExampleExtractor_Extract() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<script type="application/ld+json">{"@type": "Person", "name": "Jane Doe"}</script>`)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	e, err := extract.New().Extract(ctx, srv.URL, nil)
	if err != nil {
		log.Fatal(err)
	}

	if items, ok := e.GetExtracted()[extract.SyntaxJSONLD].([]map[string]any); ok {
		for _, item := range items {
			fmt.Println(item["@type"], item["name"])
		}
	}
	// Output:
	// Person Jane Doe
}

// Only the syntaxes that are set are extracted.
func ExampleExtractor_SetSyntaxes() {
	content := `<meta property="og:title" content="A page"><meta name="DC.title" content="A page">`

	e, err := extract.New().
		SetSyntaxes([]extract.Syntax{extract.SyntaxDublinCore}).
		Extract(context.Background(), "https://example.com/", &content)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(string(e.GetExtractedJSON()))
	// Output:
	// {
	//   "dublincore": {
	//     "properties": {
	//       "dc.title": "A page"
	//     }
	//   }
	// }
}

// With a client of its own, the timeout is that of the client.
func ExampleExtractor_SetHTTPClient() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer srv.Close()

	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not followed")
		},
	}

	_, err := extract.New().SetHTTPClient(client).Extract(context.Background(), srv.URL, nil)
	fmt.Println(err != nil && strings.Contains(err.Error(), "redirects are not followed"))
	// Output:
	// true
}

// A response over the limit is rejected.
func ExampleExtractor_SetMaxBodySize() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, strings.Repeat("x", 200))
	}))
	defer srv.Close()

	_, err := extract.New().SetMaxBodySize(100).Extract(context.Background(), srv.URL, nil)

	var fe *extract.FetchError
	if errors.As(err, &fe) {
		fmt.Println(fe.Err)
	}
	// Output:
	// response body exceeds limit of 100 bytes
}

// An error in one syntax does not keep the others from being extracted.
func ExampleExtractor_GetErrors() {
	content := `<meta property="og:title" content="A page"><script type="application/ld+json">{invalid}</script>`

	e, err := extract.New().Extract(context.Background(), "https://example.com/", &content)
	if err != nil {
		log.Fatal(err)
	}

	for _, err := range e.GetErrors() {
		var pe *extract.ParseError
		if errors.As(err, &pe) {
			fmt.Println("failed:", pe.Syntax)
		}
	}
	if og, ok := e.GetExtracted()[extract.SyntaxOpenGraph].(*extractor.OpenGraph); ok {
		fmt.Println("title:", og.Title)
	}
	// Output:
	// failed: json-ld
	// title: A page
}

// The configuration is checked before any request is sent.
func ExampleConfigError() {
	_, err := extract.New().SetFetchTimeout(0).Extract(context.Background(), "https://example.com/", nil)

	var ce *extract.ConfigError
	if errors.As(err, &ce) {
		fmt.Printf("%s: %v\n", ce.Field, ce.Err)
	}
	// Output:
	// fetchTimeout: must be greater than 0
}

// A FetchError names the URL that could not be fetched.
func ExampleFetchError() {
	_, err := extract.New().Extract(context.Background(), "file:///etc/hosts", nil)

	var fe *extract.FetchError
	if errors.As(err, &fe) {
		fmt.Println(fe.URL)
		fmt.Println(fe.Err)
	}
	// Output:
	// file:///etc/hosts
	// unsupported URL scheme: only http and https are allowed
}

// A small document can have a large result: each item is the value of two properties of
// the one around it here, so the result doubles with each level.
func ExampleExtractor_SetMaxResultSize() {
	content := strings.Repeat(`<div class="h-item p-first p-second">`, 30)

	e, err := extract.New().
		SetSyntaxes([]extract.Syntax{extract.SyntaxMicroformats}).
		SetMaxResultSize(1024*1024).
		Extract(context.Background(), "https://example.com/", &content)
	if err != nil {
		log.Fatal(err)
	}

	for _, err := range e.GetErrors() {
		fmt.Println(err, errors.Is(err, extract.ErrMaxResultSize))
	}
	// Output:
	// parse "microformats": result exceeds the size limit true
}
