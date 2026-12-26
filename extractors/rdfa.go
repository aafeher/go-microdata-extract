package extractor

import (
	"golang.org/x/net/html"
	"io"
	"strings"
)

// RDFaItem represents a single RDFa item extracted from HTML.
type RDFaItem struct {
	Vocab      string         `json:"vocab,omitempty"`
	Type       string         `json:"type,omitempty"`
	Resource   *string        `json:"resource,omitempty"`
	About      *string        `json:"about,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
}

// ParseRDFa extracts RDFa structured data from HTML content.
// A document whose result is larger than DefaultMaxResultSize has no result and the error ErrMaxResultSize.
func ParseRDFa(URL string, htmlContent string) ([]RDFaItem, []error) {
	return ParseRDFaLimit(URL, htmlContent, DefaultMaxResultSize)
}

// ParseRDFaLimit is ParseRDFa with a limit of maxSize bytes on the size of the result. The size is that of the names,
// with the vocabulary or the prefix they are resolved with, and the values.
func ParseRDFaLimit(URL string, htmlContent string, maxSize int64) ([]RDFaItem, []error) {
	return parseRDFaFrom(URL, strings.NewReader(htmlContent), maxSize)
}

func parseRDFaFrom(baseURL string, r io.Reader, maxSize int64) ([]RDFaItem, []error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, []error{err}
	}
	prefixes := collectRDFaPrefixes(doc)

	var items []RDFaItem
	size := &budget{max: maxSize}
	walkRDFa(doc, "", prefixes, baseURL, &items, size)
	if size.exceeded {
		return nil, []error{ErrMaxResultSize}
	}
	return items, nil
}

func walkRDFa(n *html.Node, vocab string, prefixes map[string]string, baseURL string, items *[]RDFaItem, size *budget) {
	if n.Type == html.ElementNode {
		if v := getAttrVal(n, "vocab"); v != "" {
			vocab = v
		}
		typeof := getAttrVal(n, "typeof")
		prop := getAttrVal(n, "property")
		if typeof != "" && prop == "" {
			var extraItems []RDFaItem
			item := buildRDFaItem(n, typeof, vocab, prefixes, baseURL, &extraItems, size)
			*items = append(*items, item)
			*items = append(*items, extraItems...)
			return
		}
	}
	for c := n.FirstChild; c != nil && !size.exceeded; c = c.NextSibling {
		walkRDFa(c, vocab, prefixes, baseURL, items, size)
	}
}

func buildRDFaItem(n *html.Node, typeof, vocab string, prefixes map[string]string, baseURL string, extraItems *[]RDFaItem, size *budget) RDFaItem {
	item := RDFaItem{
		Properties: make(map[string]any),
	}
	if vocab != "" {
		item.Vocab = vocab
	}
	item.Type = resolveRDFaTerm(typeof, vocab, prefixes)
	size.addStrings(item.Vocab, item.Type)
	if resource := getAttrVal(n, "resource"); resource != "" {
		resolved := resolveURL(baseURL, resource)
		item.Resource = &resolved
		size.addStrings(resolved)
	}
	if about := getAttrVal(n, "about"); about != "" {
		resolved := resolveURL(baseURL, about)
		item.About = &resolved
		size.addStrings(resolved)
	}
	collectRDFaProperties(n, &item, vocab, prefixes, baseURL, extraItems, size)
	return item
}

func collectRDFaProperties(n *html.Node, item *RDFaItem, vocab string, prefixes map[string]string, baseURL string, extraItems *[]RDFaItem, size *budget) {
	for c := n.FirstChild; c != nil && !size.exceeded; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if v := getAttrVal(c, "vocab"); v != "" {
			vocab = v
		}
		prop := getAttrVal(c, "property")
		typeof := getAttrVal(c, "typeof")
		switch {
		case prop != "" && typeof != "":
			subItem := buildRDFaItem(c, typeof, vocab, prefixes, baseURL, extraItems, size)
			propKey := resolveRDFaTerm(prop, vocab, prefixes)
			size.addStrings(propKey)
			item.Properties[propKey] = appendValue(item.Properties[propKey], &subItem)
		case prop != "":
			propKey := resolveRDFaTerm(prop, vocab, prefixes)
			val := getRDFaPropertyValue(c, baseURL)
			size.addStrings(propKey, val)
			item.Properties[propKey] = appendValue(item.Properties[propKey], val)
			collectRDFaProperties(c, item, vocab, prefixes, baseURL, extraItems, size)
		case typeof != "":
			sibling := buildRDFaItem(c, typeof, vocab, prefixes, baseURL, extraItems, size)
			*extraItems = append(*extraItems, sibling)
		default:
			collectRDFaProperties(c, item, vocab, prefixes, baseURL, extraItems, size)
		}
	}
}

func getRDFaPropertyValue(n *html.Node, baseURL string) string {
	if content := getAttrVal(n, "content"); content != "" {
		return content
	}
	if datetime := getAttrVal(n, "datetime"); datetime != "" {
		return datetime
	}
	if href := getAttrVal(n, "href"); href != "" {
		return resolveURL(baseURL, href)
	}
	if src := getAttrVal(n, "src"); src != "" {
		return resolveURL(baseURL, src)
	}
	if resource := getAttrVal(n, "resource"); resource != "" {
		return resolveURL(baseURL, resource)
	}
	return getTextContent(n)
}

func resolveRDFaTerm(term, vocab string, prefixes map[string]string) string {
	if strings.HasPrefix(term, "http://") || strings.HasPrefix(term, "https://") {
		return term
	}
	if idx := strings.Index(term, ":"); idx > 0 {
		prefix := term[:idx]
		local := term[idx+1:]
		if uri, ok := prefixes[prefix]; ok {
			return uri + local
		}
	}
	if vocab != "" {
		return vocab + term
	}
	return term
}

func collectRDFaPrefixes(doc *html.Node) map[string]string {
	prefixes := make(map[string]string)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if prefix := getAttrVal(n, "prefix"); prefix != "" {
				parseRDFaPrefixes(prefix, prefixes)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return prefixes
}

func parseRDFaPrefixes(prefixStr string, prefixes map[string]string) {
	parts := strings.Fields(prefixStr)
	for i := 0; i+1 < len(parts); i += 2 {
		key := strings.TrimSuffix(parts[i], ":")
		prefixes[key] = parts[i+1]
	}
}
