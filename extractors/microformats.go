package extractor

import (
	"golang.org/x/net/html"
	"io"
	"strings"
)

// MicroformatItem represents a single Microformats2 item extracted from HTML.
type MicroformatItem struct {
	Type       []string           `json:"type,omitempty"`
	Properties map[string]any     `json:"properties,omitempty"`
	Children   []*MicroformatItem `json:"children,omitempty"`
}

// microformatItemSize is what an item counts besides its names and values: about the size of the JSON around them. An
// item can be repeated so many times that this makes up most of the result.
const microformatItemSize = 40

// ParseMicroformats extracts Microformats2 items from htmlContent, resolving relative u-* URL values against URL.
// A document whose result is larger than DefaultMaxResultSize has no result and the error ErrMaxResultSize.
func ParseMicroformats(URL string, htmlContent string) ([]MicroformatItem, []error) {
	return ParseMicroformatsLimit(URL, htmlContent, DefaultMaxResultSize)
}

// ParseMicroformatsLimit is ParseMicroformats with a limit of maxSize bytes on the size of the result. The size is that
// of the names and the values, and 40 bytes for each item. An item that is the value of several properties counts once for each, as it is written
// once for each when the result is encoded.
func ParseMicroformatsLimit(URL string, htmlContent string, maxSize int64) ([]MicroformatItem, []error) {
	return parseMicroformatsFrom(URL, strings.NewReader(htmlContent), maxSize)
}

func parseMicroformatsFrom(baseURL string, r io.Reader, maxSize int64) ([]MicroformatItem, []error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, []error{err}
	}
	var items []MicroformatItem
	size := &budget{max: maxSize}
	walkMicroformats(doc, baseURL, &items, size)
	if size.exceeded {
		return nil, []error{ErrMaxResultSize}
	}
	return items, nil
}

func walkMicroformats(n *html.Node, baseURL string, items *[]MicroformatItem, size *budget) {
	if n.Type == html.ElementNode {
		if hClasses := mfRootClasses(n); len(hClasses) > 0 {
			item := buildMicroformatItem(n, hClasses, baseURL, size)
			*items = append(*items, *item)
			return
		}
	}
	for c := n.FirstChild; c != nil && !size.exceeded; c = c.NextSibling {
		walkMicroformats(c, baseURL, items, size)
	}
}

func buildMicroformatItem(n *html.Node, hClasses []string, baseURL string, size *budget) *MicroformatItem {
	item := &MicroformatItem{
		Type:       hClasses,
		Properties: make(map[string]any),
	}
	if size.add(microformatItemSize) && size.addStrings(hClasses...) {
		collectMicroformatProperties(n, item, baseURL, size)
	}
	return item
}

func collectMicroformatProperties(n *html.Node, item *MicroformatItem, baseURL string, size *budget) {
	for c := n.FirstChild; c != nil && !size.exceeded; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		classes := mfClasses(c)
		hClasses := filterPrefix(classes, "h-")
		pClasses := filterPrefix(classes, "p-")
		uClasses := filterPrefix(classes, "u-")
		dtClasses := filterPrefix(classes, "dt-")
		eClasses := filterPrefix(classes, "e-")

		isRoot := len(hClasses) > 0
		isProp := len(pClasses)+len(uClasses)+len(dtClasses)+len(eClasses) > 0

		switch {
		case isRoot && isProp:
			// nested item acting as a property value
			before := size.used
			nested := buildMicroformatItem(c, hClasses, baseURL, size)
			nestedSize := size.used - before
			// The size of the item was counted once while it was built, which is not for a property yet.
			size.used = before
			for _, props := range [][]string{pClasses, uClasses, dtClasses, eClasses} {
				addMicroformatValue(item, props, nested, nestedSize, size)
			}
		case isRoot:
			// child root item → Children
			nested := buildMicroformatItem(c, hClasses, baseURL, size)
			item.Children = append(item.Children, nested)
		default:
			// A value is the same for all the properties of its kind, so it is made once.
			if len(pClasses) > 0 {
				value := mfTextValue(c)
				addMicroformatValue(item, pClasses, value, int64(len(value)), size)
			}
			if len(uClasses) > 0 {
				value := mfURLValue(c, baseURL)
				addMicroformatValue(item, uClasses, value, int64(len(value)), size)
			}
			if len(dtClasses) > 0 {
				value := mfDatetimeValue(c)
				addMicroformatValue(item, dtClasses, value, int64(len(value)), size)
			}
			if len(eClasses) > 0 {
				value := mfEmbeddedValue(c)
				addMicroformatValue(item, eClasses, value, int64(len(value)), size)
			}
			collectMicroformatProperties(c, item, baseURL, size)
		}
	}
}

// addMicroformatValue adds value, which is of valueSize bytes, to each of the properties props of item, as long as the
// result is within the limit.
func addMicroformatValue(item *MicroformatItem, props []string, value any, valueSize int64, size *budget) {
	for _, prop := range props {
		if !size.addStrings(prop) || !size.add(valueSize) {
			return
		}
		item.Properties[prop] = appendValue(item.Properties[prop], value)
	}
}

// mfRootClasses returns all h-* class values on an element.
func mfRootClasses(n *html.Node) []string {
	return filterPrefix(mfClasses(n), "h-")
}

// mfClasses returns all class tokens on an element.
func mfClasses(n *html.Node) []string {
	raw := getAttrVal(n, "class")
	if raw == "" {
		return nil
	}
	return strings.Fields(raw)
}

// filterPrefix returns tokens that start with the given prefix.
func filterPrefix(tokens []string, prefix string) []string {
	var out []string
	for _, t := range tokens {
		if strings.HasPrefix(t, prefix) {
			out = append(out, t)
		}
	}
	return out
}

// mfTextValue returns the plain-text value for a p-* property.
func mfTextValue(n *html.Node) string {
	if n.Data == "abbr" || n.Data == "link" {
		if v := getAttrVal(n, "title"); v != "" {
			return v
		}
	}
	if n.Data == "data" || n.Data == "input" {
		if v := getAttrVal(n, "value"); v != "" {
			return v
		}
	}
	if n.Data == "img" || n.Data == "area" {
		if v := getAttrVal(n, "alt"); v != "" {
			return v
		}
	}
	return strings.TrimSpace(mfInnerText(n))
}

// mfURLValue returns the URL value for a u-* property, resolved against baseURL.
func mfURLValue(n *html.Node, baseURL string) string {
	switch n.Data {
	case "a", "area", "link":
		if v := getAttrVal(n, "href"); v != "" {
			return resolveURL(baseURL, v)
		}
	case "img", "video", "audio", "source", "iframe", "embed":
		if v := getAttrVal(n, "src"); v != "" {
			return resolveURL(baseURL, v)
		}
	case "object":
		if v := getAttrVal(n, "data"); v != "" {
			return resolveURL(baseURL, v)
		}
	case "form":
		if v := getAttrVal(n, "action"); v != "" {
			return resolveURL(baseURL, v)
		}
	}
	return strings.TrimSpace(mfInnerText(n))
}

// mfDatetimeValue returns the datetime value for a dt-* property.
func mfDatetimeValue(n *html.Node) string {
	switch n.Data {
	case "time", "ins", "del":
		if v := getAttrVal(n, "datetime"); v != "" {
			return v
		}
	case "abbr":
		if v := getAttrVal(n, "title"); v != "" {
			return v
		}
	case "data", "input":
		if v := getAttrVal(n, "value"); v != "" {
			return v
		}
	}
	return strings.TrimSpace(mfInnerText(n))
}

// mfEmbeddedValue returns the inner HTML for an e-* property.
func mfEmbeddedValue(n *html.Node) string {
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&sb, c)
	}
	return strings.TrimSpace(sb.String())
}

// mfInnerText returns the concatenated text content of a node and its descendants.
func mfInnerText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}
