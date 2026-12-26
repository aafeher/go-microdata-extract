package extractor

import (
	"reflect"
	"testing"
	"time"
)

// TestParse_SubPropertyWithoutBase checks that a sub-property of a song or an actor
// that no song or actor precedes begins one. It had the parsers panic.
func TestParse_SubPropertyWithoutBase(t *testing.T) {
	tests := []struct {
		property string
		content  string
		music    *Music
		video    *Video
	}{
		{property: "music:song:disc", content: "1", music: &Music{Song: []MusicSong{{Disc: 1}}}},
		{property: "music:song:track", content: "2", music: &Music{Song: []MusicSong{{Track: 2}}}},
		{property: "video:actor:role", content: "x", video: &Video{Actor: []VideoActor{{Role: "x"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.property, func(t *testing.T) {
			og, _ := ParseOpenGraph("", `<meta property="`+tt.property+`" content="`+tt.content+`">`)
			if og == nil || !reflect.DeepEqual(og.Music, tt.music) || !reflect.DeepEqual(og.Video, tt.video) {
				t.Errorf("ParseOpenGraph() = %+v", og)
			}
			xc, _ := ParseXCards("", `<meta name="`+tt.property+`" content="`+tt.content+`">`)
			if xc == nil || !reflect.DeepEqual(xc.Music, tt.music) || !reflect.DeepEqual(xc.Video, tt.video) {
				t.Errorf("ParseXCards() = %+v", xc)
			}
		})
	}
}

// TestParseXCards_FillsTimes checks that a time X Cards lack is taken from
// OpenGraph, and that one they have is kept. A time that is not in UTC had the
// parser panic in both cases.
func TestParseXCards_FillsTimes(t *testing.T) {
	const ogTime = `<meta property="article:published_time" content="2024-01-02T03:04:05+02:00">`
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "missing", content: `<meta name="article:section" content="s">` + ogTime, want: "2024-01-02T03:04:05+02:00"},
		{name: "present", content: `<meta name="article:published_time" content="2023-01-02T03:04:05+05:00">` + ogTime, want: "2023-01-02T03:04:05+05:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			xc, errs := ParseXCards("", tt.content)
			if xc == nil || xc.Article == nil || len(errs) != 0 {
				t.Fatalf("ParseXCards() = %+v, %v", xc, errs)
			}
			if got := xc.Article.PublishedTime.Format(time.RFC3339); got != tt.want {
				t.Errorf("PublishedTime = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestParseTimeSafely_Offset checks that a time with an offset that cannot be encoded
// as JSON is taken for none: one such time had the whole result fail to be encoded.
func TestParseTimeSafely_Offset(t *testing.T) {
	if got := parseTimeSafely("2024-01-01T00:00:00+24:00"); !got.IsZero() {
		t.Errorf("parseTimeSafely() = %v, want the zero time", got)
	}
	if got := parseTimeSafely("2024-01-01T00:00:00+23:00"); got.IsZero() {
		t.Error("parseTimeSafely() = the zero time for a valid offset")
	}
}
