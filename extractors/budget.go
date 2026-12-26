package extractor

import "errors"

// DefaultMaxResultSize is the limit on the size of a result that ParseMicroformats and ParseRDFa apply: 50 MB.
const DefaultMaxResultSize int64 = 50 * 1024 * 1024

// ErrMaxResultSize is the error of a document whose result is over the limit on its size.
var ErrMaxResultSize = errors.New("result exceeds the size limit")

// budget keeps count of the size of a result while it is put together, so that a document whose result outgrows the
// limit is given up before the result takes up the memory.
type budget struct {
	max      int64
	used     int64 // never more than max
	exceeded bool
}

// add counts n bytes and reports whether the result is within the limit.
func (b *budget) add(n int64) bool {
	if b.exceeded || n > b.max-b.used {
		b.exceeded = true
		return false
	}
	b.used += n
	return true
}

// addStrings counts the lengths of values and reports whether the result is within the limit.
func (b *budget) addStrings(values ...string) bool {
	for _, value := range values {
		if !b.add(int64(len(value))) {
			return false
		}
	}
	return !b.exceeded
}
