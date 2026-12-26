package extract

import (
	"bytes"
	"reflect"
	"time"
)

// jsonIndent is the indentation of GetExtractedJSON for each level.
const jsonIndent = "  "

// fitsSize reports whether the names and the values of result are within maxSize bytes together.
func fitsSize(result any, maxSize int64) bool {
	left := maxSize
	return takeSize(reflect.ValueOf(result), &left)
}

// takeSize takes the size of v from left, and reports whether there was enough left of it.
func takeSize(v reflect.Value, left *int64) bool {
	switch v.Kind() {
	case reflect.String:
		*left -= int64(v.Len())
	case reflect.Pointer, reflect.Interface:
		// The zero Value of a nil pointer is counted as nothing.
		return takeSize(v.Elem(), left)
	case reflect.Slice:
		for i := range v.Len() {
			if !takeSize(v.Index(i), left) {
				return false
			}
		}
	case reflect.Map:
		for iter := v.MapRange(); iter.Next(); {
			if !takeSize(iter.Key(), left) || !takeSize(iter.Value(), left) {
				return false
			}
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			break // of a fixed size
		}
		for i := range v.NumField() {
			if !takeSize(v.Field(i), left) {
				return false
			}
		}
	}
	return *left >= 0
}

// indentJSON returns src, which is valid compact JSON, indented the way json.Indent does, or src as it is when that
// would take up more than maxSize bytes: the indentation of a value grows with its depth, so that of a document nested
// deeply can be many times the size of its content.
func indentJSON(src []byte, maxSize int64) []byte {
	var out bytes.Buffer
	depth := 0
	newline := func() bool {
		if int64(out.Len())+1+int64(depth)*int64(len(jsonIndent)) > maxSize {
			return false
		}
		out.WriteByte('\n')
		for range depth {
			out.WriteString(jsonIndent)
		}
		return true
	}

	inString, escaped := false, false
	for i, c := range src {
		fits := true
		switch {
		case inString:
			out.WriteByte(c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
		case c == '"':
			inString = true
			out.WriteByte(c)
		case c == '{' || c == '[':
			depth++
			out.WriteByte(c)
			if src[i+1] != c+2 { // '}' and ']' are two after '{' and '['
				fits = newline()
			}
		case c == '}' || c == ']':
			depth--
			if src[i-1] != c-2 {
				fits = newline()
			}
			out.WriteByte(c)
		case c == ',':
			out.WriteByte(c)
			fits = newline()
		case c == ':':
			out.WriteString(": ")
		default:
			out.WriteByte(c)
		}
		if !fits {
			return src
		}
	}
	return out.Bytes()
}
