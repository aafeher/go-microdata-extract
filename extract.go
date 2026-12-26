// Package extract provides an HTML structured-metadata extractor that supports
// OpenGraph, X Cards, JSON-LD, W3C Microdata, RDFa, Dublin Core, and Microformats2.
// Call New() to create an Extractor, configure it with the Set* methods, then call
// Extract() to fetch or parse HTML and retrieve the results via Get* methods.
package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	extractor "github.com/aafeher/go-microdata-extract/extractors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// FetchError is returned when the HTTP fetch step fails (network error or non-200 status).
type FetchError struct {
	URL string
	Err error
}

func (e *FetchError) Error() string { return fmt.Sprintf("fetch %q: %s", e.URL, e.Err) }
func (e *FetchError) Unwrap() error { return e.Err }

// ParseError wraps a parser error together with the syntax that produced it.
type ParseError struct {
	Syntax Syntax
	Err    error
}

func (e *ParseError) Error() string { return fmt.Sprintf("parse %q: %s", e.Syntax, e.Err) }
func (e *ParseError) Unwrap() error { return e.Err }

// ConfigError is returned by Extract when the Extractor is misconfigured.
type ConfigError struct {
	Field string
	Err   error
}

func (e *ConfigError) Error() string { return fmt.Sprintf("config %q: %s", e.Field, e.Err) }
func (e *ConfigError) Unwrap() error { return e.Err }

type (
	// Extractor is a struct used for extracting metadata from web content or a provided URL. It utilizes various processors.
	Extractor struct {
		cfg       config
		url       string
		content   string
		extracted map[Syntax]any
		errs      []error
	}

	// config represents configuration settings for an Extractor, including syntax options, user agent, and fetch timeout.
	config struct {
		syntaxes      []Syntax
		userAgent     string
		fetchTimeout  uint8
		httpClient    *http.Client
		maxBodySize   int64
		maxResultSize int64
	}

	processor struct {
		Name Syntax
		Func func() (any, []error)
	}

	Syntax string
)

const (
	// SyntaxOpenGraph is the identifier used for the Open Graph metadata syntax.
	SyntaxOpenGraph Syntax = "opengraph"

	// SyntaxXCards is the identifier used for the X Cards metadata syntax.
	SyntaxXCards Syntax = "xcards"

	// SyntaxJSONLD is the identifier used for the JSON-LD metadata syntax.
	SyntaxJSONLD Syntax = "json-ld"

	// SyntaxMicrodata is the identifier used for the W3C Microdata metadata syntax.
	SyntaxMicrodata Syntax = "microdata"

	// SyntaxRDFa is the identifier used for the RDFa metadata syntax.
	SyntaxRDFa Syntax = "rdfa"

	// SyntaxDublinCore is the identifier used for the Dublin Core metadata syntax.
	SyntaxDublinCore Syntax = "dublincore"

	// SyntaxMicroformats is the identifier used for the Microformats2 metadata syntax.
	SyntaxMicroformats Syntax = "microformats"
)

var defaultSyntaxes = []Syntax{SyntaxOpenGraph, SyntaxXCards, SyntaxJSONLD, SyntaxMicrodata, SyntaxRDFa, SyntaxDublinCore, SyntaxMicroformats}

// DefaultSyntaxes returns a copy of the default syntax list used by New().
// Callers may iterate over it or pass a subset to SetSyntaxes.
func DefaultSyntaxes() []Syntax {
	cp := make([]Syntax, len(defaultSyntaxes))
	copy(cp, defaultSyntaxes)
	return cp
}

// New creates a new instance of Extractor with default configurations and an empty map for extracted data.
func New() *Extractor {
	e := &Extractor{
		extracted: make(map[Syntax]any),
	}

	e.setConfigDefaults()

	return e
}

// ErrMaxResultSize is the error of a syntax whose result is over the limit set with SetMaxResultSize. It is wrapped in
// the ParseError of the syntax, so it can be told with errors.Is.
var ErrMaxResultSize = extractor.ErrMaxResultSize

const defaultMaxBodySize int64 = 10 * 1024 * 1024 // 10 MB

// setConfigDefaults initializes the Extractor with default configuration settings.
func (e *Extractor) setConfigDefaults() {
	e.cfg = config{
		syntaxes:      defaultSyntaxes,
		userAgent:     "go-microdata-extract (+https://github.com/aafeher/go-microdata-extract/blob/main/README.md)",
		fetchTimeout:  3,
		maxBodySize:   defaultMaxBodySize,
		maxResultSize: extractor.DefaultMaxResultSize,
	}
}

// SetSyntaxes sets the syntaxes that the Extractor will use for parsing metadata. Filters out unsupported syntaxes.
// syntaxes: A slice of Syntax representing the desired syntaxes.
// Returns the updated Extractor instance.
func (e *Extractor) SetSyntaxes(syntaxes []Syntax) *Extractor {
	if len(syntaxes) == 0 {
		return e
	}

	syntaxesToSet := make([]Syntax, 0)
	for _, syntax := range syntaxes {
		if slices.Contains(defaultSyntaxes, syntax) {
			syntaxesToSet = append(syntaxesToSet, syntax)
		}
	}
	if len(syntaxesToSet) == 0 {
		return e
	}

	e.cfg.syntaxes = syntaxesToSet

	return e
}

// SetUserAgent sets the User-Agent header for the HTTP client used by the Extractor.
// userAgent: A string representing the User-Agent to set for HTTP requests.
// Returns the updated Extractor instance.
func (e *Extractor) SetUserAgent(userAgent string) *Extractor {
	e.cfg.userAgent = userAgent

	return e
}

// SetFetchTimeout sets the HTTP client's fetch timeout value in seconds.
// fetchTimeout: A uint8 value representing the timeout duration in seconds.
// Returns the updated Extractor instance.
func (e *Extractor) SetFetchTimeout(fetchTimeout uint8) *Extractor {
	e.cfg.fetchTimeout = fetchTimeout

	return e
}

// SetHTTPClient injects a custom HTTP client to use for all fetch operations.
// When set, the client's own timeout and transport are used instead of the fetchTimeout setting.
// Returns the updated Extractor instance.
func (e *Extractor) SetHTTPClient(client *http.Client) *Extractor {
	e.cfg.httpClient = client

	return e
}

// SetMaxBodySize sets the maximum number of bytes read from an HTTP response body.
// Responses larger than this limit are rejected with a FetchError. Default is 10 MB.
// Returns the updated Extractor instance.
func (e *Extractor) SetMaxBodySize(size int64) *Extractor {
	e.cfg.maxBodySize = size

	return e
}

// SetMaxResultSize sets the maximum size in bytes of the result of each syntax: that of its names and values, and 40
// bytes for each Microformats item. A small document can have a result many times its own size, as a Microformats item
// that is the value of several properties counts once for each, and an RDFa name counts with its vocabulary.
// A syntax whose result is larger has no result, and a ParseError that wraps ErrMaxResultSize; the other syntaxes are
// not affected. GetExtractedJSON leaves out the indentation if the JSON would be larger than this with it.
// Default is 50 MB. Returns the updated Extractor instance.
func (e *Extractor) SetMaxResultSize(size int64) *Extractor {
	e.cfg.maxResultSize = size

	return e
}

// GetSyntaxes returns a copy of the currently configured syntax list.
func (e *Extractor) GetSyntaxes() []Syntax {
	cp := make([]Syntax, len(e.cfg.syntaxes))
	copy(cp, e.cfg.syntaxes)
	return cp
}

// GetUserAgent returns the User-Agent string used for HTTP requests.
func (e *Extractor) GetUserAgent() string {
	return e.cfg.userAgent
}

// GetFetchTimeout returns the HTTP fetch timeout in seconds.
func (e *Extractor) GetFetchTimeout() uint8 {
	return e.cfg.fetchTimeout
}

// GetHTTPClient returns the custom HTTP client, or nil if none was set.
func (e *Extractor) GetHTTPClient() *http.Client {
	return e.cfg.httpClient
}

// GetMaxBodySize returns the maximum response body size in bytes.
func (e *Extractor) GetMaxBodySize() int64 {
	return e.cfg.maxBodySize
}

// GetMaxResultSize returns the maximum size of the result of each syntax in bytes.
func (e *Extractor) GetMaxResultSize() int64 {
	return e.cfg.maxResultSize
}

// Extract retrieves metadata from the specified URL or provided content and processes it using various parsers.
// ctx: A context for cancellation and timeout control of the HTTP fetch.
// url: The URL to extract metadata from.
// urlContent: Optional pointer to a string containing HTML content. If nil, the content at the URL will be fetched.
func (e *Extractor) Extract(ctx context.Context, url string, urlContent *string) (*Extractor, error) {
	// A new list and a new map, not emptied ones: the caller may still hold those GetErrors and GetExtracted returned.
	e.errs = nil
	e.extracted = make(map[Syntax]any)

	if e.cfg.httpClient == nil && e.cfg.fetchTimeout == 0 {
		err := &ConfigError{Field: "fetchTimeout", Err: fmt.Errorf("must be greater than 0")}
		e.errs = append(e.errs, err)
		return e, err
	}
	if e.cfg.maxBodySize <= 0 {
		err := &ConfigError{Field: "maxBodySize", Err: fmt.Errorf("must be greater than 0")}
		e.errs = append(e.errs, err)
		return e, err
	}

	if e.cfg.maxResultSize <= 0 {
		err := &ConfigError{Field: "maxResultSize", Err: fmt.Errorf("must be greater than 0")}
		e.errs = append(e.errs, err)
		return e, err
	}

	var err error
	var mu sync.Mutex
	var wg sync.WaitGroup

	e.url = url
	e.content, err = e.setContent(ctx, urlContent)
	if err != nil {
		e.errs = append(e.errs, err)
		return e, err
	}

	var processors []processor

	if slices.Contains(e.cfg.syntaxes, SyntaxOpenGraph) {
		processors = append(processors, processor{
			Name: SyntaxOpenGraph,
			Func: func() (any, []error) {
				result, errs := extractor.ParseOpenGraph(e.url, e.content)
				if result == nil {
					return nil, errs
				}
				return result, errs
			},
		})
	}
	if slices.Contains(e.cfg.syntaxes, SyntaxXCards) {
		processors = append(processors, processor{
			Name: SyntaxXCards,
			Func: func() (any, []error) {
				result, errs := extractor.ParseXCards(e.url, e.content)
				if result == nil {
					return nil, errs
				}
				return result, errs
			},
		})
	}
	if slices.Contains(e.cfg.syntaxes, SyntaxJSONLD) {
		processors = append(processors, processor{
			Name: SyntaxJSONLD,
			Func: func() (any, []error) {
				return extractor.ParseJSONLD(e.url, e.content)
			},
		})
	}
	if slices.Contains(e.cfg.syntaxes, SyntaxMicrodata) {
		processors = append(processors, processor{
			Name: SyntaxMicrodata,
			Func: func() (any, []error) {
				return extractor.ParseW3CMicrodata(e.url, e.content)
			},
		})
	}
	if slices.Contains(e.cfg.syntaxes, SyntaxRDFa) {
		processors = append(processors, processor{
			Name: SyntaxRDFa,
			Func: func() (any, []error) {
				return extractor.ParseRDFaLimit(e.url, e.content, e.cfg.maxResultSize)
			},
		})
	}
	if slices.Contains(e.cfg.syntaxes, SyntaxDublinCore) {
		processors = append(processors, processor{
			Name: SyntaxDublinCore,
			Func: func() (any, []error) {
				result, errs := extractor.ParseDublinCore(e.url, e.content)
				if result == nil {
					return nil, errs
				}
				return result, errs
			},
		})
	}
	if slices.Contains(e.cfg.syntaxes, SyntaxMicroformats) {
		processors = append(processors, processor{
			Name: SyntaxMicroformats,
			Func: func() (any, []error) {
				return extractor.ParseMicroformatsLimit(e.url, e.content, e.cfg.maxResultSize)
			},
		})
	}

	for _, proc := range processors {
		wg.Add(1)
		go func(proc processor) {
			defer wg.Done()
			extracted, errorsExtracted := proc.Func()
			// The parsers of RDFa and Microformats keep to the limit themselves, as their results can outgrow the document.
			// The result of the others is in proportion to it, so it can be measured when it is there.
			if proc.Name != SyntaxRDFa && proc.Name != SyntaxMicroformats && !fitsSize(extracted, e.cfg.maxResultSize) {
				extracted, errorsExtracted = nil, append(errorsExtracted, ErrMaxResultSize)
			}

			mu.Lock()
			defer mu.Unlock()
			e.errs = append(e.errs, wrapParseErrors(proc.Name, errorsExtracted)...)
			e.extracted[proc.Name] = extracted
		}(proc)
	}

	wg.Wait()

	return e, nil
}

// setContent sets the content for the Extractor, fetching from URL if necessary. Returns the content or an error.
func (e *Extractor) setContent(ctx context.Context, urlContent *string) (string, error) {
	if urlContent != nil {
		return *urlContent, nil
	}
	mainURLContent, err := e.fetch(ctx, e.url)

	if err != nil {
		return "", err
	}
	return string(mainURLContent), nil
}

// fetch retrieves the content from the specified URL using the provided context. Returns the fetched content as a byte slice or an error if failed.
func (e *Extractor) fetch(ctx context.Context, rawURL string) ([]byte, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, &FetchError{URL: rawURL, Err: fmt.Errorf("unsupported URL scheme: only http and https are allowed")}
	}

	var body bytes.Buffer

	client := e.cfg.httpClient
	if client == nil {
		client = &http.Client{
			Timeout: time.Duration(e.cfg.fetchTimeout) * time.Second,
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &FetchError{URL: rawURL, Err: err}
	}

	req.Header.Set("User-Agent", e.cfg.userAgent)

	response, err := client.Do(req)
	if err != nil {
		return nil, &FetchError{URL: rawURL, Err: err}
	}

	defer func(Body io.ReadCloser) {
		_ = Body.Close()
	}(response.Body)

	if response.StatusCode != http.StatusOK {
		return nil, &FetchError{URL: rawURL, Err: fmt.Errorf("received HTTP status %d", response.StatusCode)}
	}

	_, err = io.Copy(&body, io.LimitReader(response.Body, e.cfg.maxBodySize+1))
	if err != nil {
		return nil, &FetchError{URL: rawURL, Err: err}
	}
	if int64(body.Len()) > e.cfg.maxBodySize {
		return nil, &FetchError{URL: rawURL, Err: fmt.Errorf("response body exceeds limit of %d bytes", e.cfg.maxBodySize)}
	}

	return body.Bytes(), nil
}

// wrapParseErrors wraps each error in a ParseError tagged with the given syntax.
// Returns nil when errs is empty, preserving nil e.errs for callers that check len.
func wrapParseErrors(syntax Syntax, errs []error) []error {
	if len(errs) == 0 {
		return nil
	}
	wrapped := make([]error, len(errs))
	for i, err := range errs {
		wrapped[i] = &ParseError{Syntax: syntax, Err: err}
	}
	return wrapped
}

// GetExtracted returns the metadata extracted by the last Extract() call as a map by syntax. The map is empty if that
// call returned an error. The results of earlier calls on the same Extractor are not kept.
func (e *Extractor) GetExtracted() map[Syntax]any {
	return e.extracted
}

// GetErrors returns the errors of the last Extract() call: its parse errors, or the configuration or fetch error it
// returned. The errors of earlier calls on the same Extractor are not kept.
func (e *Extractor) GetErrors() []error {
	return e.errs
}

// GetExtractedJSON returns the extracted metadata as a JSON-formatted byte array with indentation. The indentation is
// left out if the JSON would be larger than the limit set with SetMaxResultSize with it.
func (e *Extractor) GetExtractedJSON() json.RawMessage {
	extractedJSON, errJSON := json.Marshal(e.extracted)
	if errJSON != nil {
		e.errs = append(e.errs, errJSON)
		return nil
	}

	return indentJSON(extractedJSON, e.cfg.maxResultSize)
}
