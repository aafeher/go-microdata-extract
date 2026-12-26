package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	extract "github.com/aafeher/go-microdata-extract/extractors"
)

func TestExtractor_setConfigDefaults(t *testing.T) {
	tests := []struct {
		name string
		e    *Extractor
		want config
	}{
		{
			name: "default config",
			e:    &Extractor{},
			want: config{
				syntaxes:     defaultSyntaxes,
				userAgent:    "go-microdata-extract (+https://github.com/aafeher/go-microdata-extract/blob/main/README.md)",
				fetchTimeout: 3,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.e.setConfigDefaults()

			if !areSyntaxSlicesEqual(test.e.cfg.syntaxes, test.want.syntaxes) || test.e.cfg.userAgent != test.want.userAgent || test.e.cfg.fetchTimeout != test.want.fetchTimeout || test.e.cfg.httpClient != test.want.httpClient {
				t.Errorf("expected %v, got %v", test.want, test.e.cfg)
			}
		})
	}
}

func TestExtractor_SetSyntaxes(t *testing.T) {
	tests := []struct {
		name     string
		syntaxes []Syntax
		want     []Syntax
	}{
		{
			name:     "Empty syntax list",
			syntaxes: []Syntax{},
			want:     defaultSyntaxes,
		},
		{
			name:     "invalid syntax list",
			syntaxes: []Syntax{"a"},
			want:     defaultSyntaxes,
		},
		{
			name:     "mixed syntax list",
			syntaxes: []Syntax{"a", SyntaxOpenGraph},
			want:     []Syntax{SyntaxOpenGraph},
		},
		{
			name:     "valid syntax list",
			syntaxes: []Syntax{SyntaxOpenGraph},
			want:     []Syntax{SyntaxOpenGraph},
		},
		{
			name:     "full syntax list",
			syntaxes: defaultSyntaxes,
			want:     defaultSyntaxes,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := New()
			e.SetSyntaxes(test.syntaxes)
			if !areSyntaxSlicesEqual(e.cfg.syntaxes, test.want) {
				t.Errorf("expected %q, got %q", test.want, e.cfg.userAgent)
			}
		})
	}
}

func TestExtractor_SetUserAgent(t *testing.T) {
	tests := []struct {
		name      string
		userAgent string
		want      string
	}{
		{
			name:      "Empty User Agent",
			userAgent: "",
			want:      "",
		},
		{
			name:      "Normal User Agent",
			userAgent: "Mozilla/5.0 Firefox/61.0",
			want:      "Mozilla/5.0 Firefox/61.0",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := New()
			e.SetUserAgent(test.userAgent)
			if e.cfg.userAgent != test.want {
				t.Errorf("expected %q, got %q", test.want, e.cfg.userAgent)
			}
		})
	}
}

func TestExtractor_SetFetchTimeout(t *testing.T) {
	tests := []struct {
		name    string
		timeout uint8
	}{
		{
			name:    "PositiveTimeout",
			timeout: 5,
		},
		{
			name:    "ZeroTimeout",
			timeout: 0,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := New()
			e.SetFetchTimeout(test.timeout)
			if e.cfg.fetchTimeout != test.timeout {
				t.Errorf("expected %v, got %v", test.timeout, e.cfg.fetchTimeout)
			}
		})
	}
}

func TestExtractor_Extract(t *testing.T) {
	server := testServer()
	defer server.Close()

	tests := []struct {
		name      string
		url       string
		content   *string
		err       *string
		extracted map[Syntax]any
		errs      []error
	}{
		{
			name:      "testServer index page",
			url:       server.URL,
			content:   nil,
			err:       pointerOfString(fmt.Sprintf("fetch %q: received HTTP status 404", server.URL)),
			extracted: map[Syntax]any{},
			errs:      []error{&FetchError{URL: server.URL, Err: fmt.Errorf("received HTTP status 404")}},
		},
		{
			name:    "page with no structured data",
			url:     server.URL,
			content: pointerOfString("<html>error</p></html>"),
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":    nil,
				"xcards":       nil,
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-01-opengraph-minimal",
			url:     fmt.Sprintf("%s/test-01-opengraph-minimal.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:  "website",
					Title: "go-microdata-extract",
					URL:   "https://github.com/aafeher/go-microdata-extract",
				},
				"xcards": &extract.XCards{
					Type:  "website",
					Title: "go-microdata-extract",
					URL:   "https://github.com/aafeher/go-microdata-extract",
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-02-opengraph-optional",
			url:     fmt.Sprintf("%s/test-02-opengraph-optional.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with optional metadata`,
					Determiner:  "the",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "https://picsum.photos/200/300",
						},
						{
							URL: "https://picsum.photos/210/310",
						},
					},
					Locale: "en_GB",
					LocaleAlternate: []string{
						"hu_HU",
						"fr_FR",
					},
					SiteName: "go-microdata-extract",
					OpenGraphAudio: []extract.OpenGraphAudio{
						{
							URL: "https://example.com/bond/theme.mp3",
						},
					},
					OpenGraphVideo: []extract.OpenGraphVideo{
						{
							URL: "https://example.com/bond/trailer.swf",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with optional metadata`,
					Determiner:  "the",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "https://picsum.photos/200/300",
						},
						{
							URL: "https://picsum.photos/210/310",
						},
					},
					Locale: "en_GB",
					LocaleAlternate: []string{
						"hu_HU",
						"fr_FR",
					},
					SiteName: "go-microdata-extract",
					OpenGraphAudio: []extract.OpenGraphAudio{
						{
							URL: "https://example.com/bond/theme.mp3",
						},
					},
					OpenGraphVideo: []extract.OpenGraphVideo{
						{
							URL: "https://example.com/bond/trailer.swf",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-03-opengraph-image",
			url:     fmt.Sprintf("%s/test-03-opengraph-image.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with image`,
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "https://picsum.photos/200/300",
						},
						{
							URL:       "https://picsum.photos/210/310",
							SecureURL: "https://picsum.photos/210/310",
							Type:      "image/jpeg",
							Width:     210,
							Height:    310,
							Alt:       "image for testing",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with image`,
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "https://picsum.photos/200/300",
						},
						{
							URL:       "https://picsum.photos/210/310",
							SecureURL: "https://picsum.photos/210/310",
							Type:      "image/jpeg",
							Width:     210,
							Height:    310,
							Alt:       "image for testing",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-04-opengraph-video",
			url:     fmt.Sprintf("%s/test-04-opengraph-video.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with video`,
					OpenGraphVideo: []extract.OpenGraphVideo{
						{
							URL: "https://example.com/movie.mp4",
						},
						{
							URL:       "https://example.com/movie2.mp4",
							SecureURL: "https://secure.example.com/movie2.mp4",
							Type:      "video/mp4",
							Width:     400,
							Height:    300,
						},
					},
				},
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with video`,
					OpenGraphVideo: []extract.OpenGraphVideo{
						{
							URL: "https://example.com/movie.mp4",
						},
						{
							URL:       "https://example.com/movie2.mp4",
							SecureURL: "https://secure.example.com/movie2.mp4",
							Type:      "video/mp4",
							Width:     400,
							Height:    300,
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-05-opengraph-audio",
			url:     fmt.Sprintf("%s/test-05-opengraph-audio.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with audio`,
					OpenGraphAudio: []extract.OpenGraphAudio{
						{
							URL: "https://example.com/sound.mp3",
						},
						{
							URL:       "https://example.com/sound2.mp3",
							SecureURL: "https://secure.example.com/sound2.mp3",
							Type:      "audio/mpeg",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `OpenGraph with audio`,
					OpenGraphAudio: []extract.OpenGraphAudio{
						{
							URL: "https://example.com/sound.mp3",
						},
						{
							URL:       "https://example.com/sound2.mp3",
							SecureURL: "https://secure.example.com/sound2.mp3",
							Type:      "audio/mpeg",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-06-opengraph-music-song",
			url:     fmt.Sprintf("%s/test-06-opengraph-music-song.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `music.song`,
					Title:    `Under Pressure`,
					URL:      `http://open.spotify.com/track/2aSFLiDPreOVP6KHiWk4lF`,
					SiteName: "Spotify",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "http://o.scdn.co/image/e4c7b06c20c17156e46bbe9a71eb0703281cf345",
						},
					},
					Music: &extract.Music{
						Album:      "http://open.spotify.com/album/7rq68qYz66mNdPfidhIEFa",
						AlbumDisc:  1,
						AlbumTrack: 2,
						Duration:   236,
						Musician: []string{
							"http://open.spotify.com/artist/1dfeR4HaWDbWqFHLkxsg1d",
							"http://open.spotify.com/artist/0oSGxfWSnnOXhD2fKuz2Gy",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:     `music.song`,
					Title:    `Under Pressure`,
					URL:      `http://open.spotify.com/track/2aSFLiDPreOVP6KHiWk4lF`,
					SiteName: "Spotify",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "http://o.scdn.co/image/e4c7b06c20c17156e46bbe9a71eb0703281cf345",
						},
					},
					Music: &extract.Music{
						Album:      "http://open.spotify.com/album/7rq68qYz66mNdPfidhIEFa",
						AlbumDisc:  1,
						AlbumTrack: 2,
						Duration:   236,
						Musician: []string{
							"http://open.spotify.com/artist/1dfeR4HaWDbWqFHLkxsg1d",
							"http://open.spotify.com/artist/0oSGxfWSnnOXhD2fKuz2Gy",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-07-opengraph-music-album",
			url:     fmt.Sprintf("%s/test-07-opengraph-music-album.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:        `music.album`,
					Title:       `Greatest Hits II`,
					URL:         `http://open.spotify.com/album/7rq68qYz66mNdPfidhIEFa`,
					Description: `Greatest Hits II, an album by Queen on Spotify.`,
					SiteName:    "Spotify",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "http://o.scdn.co/image/e4c7b06c20c17156e46bbe9a71eb0703281cf345",
						},
					},
					Music: &extract.Music{
						Musician: []string{
							"http://open.spotify.com/artist/1dfeR4HaWDbWqFHLkxsg1d",
						},
						Song: []extract.MusicSong{
							{
								URL:   "http://open.spotify.com/track/0pfHfdUNVwlXA0WDXznm2C",
								Disc:  1,
								Track: 1,
							},
							{
								URL:   "http://open.spotify.com/track/2aSFLiDPreOVP6KHiWk4lF",
								Disc:  1,
								Track: 2,
							},
						},
						ReleaseDate: "2011-04-19",
					},
				},
				"xcards": &extract.XCards{
					Type:        `music.album`,
					Title:       `Greatest Hits II`,
					URL:         `http://open.spotify.com/album/7rq68qYz66mNdPfidhIEFa`,
					Description: `Greatest Hits II, an album by Queen on Spotify.`,
					SiteName:    "Spotify",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "http://o.scdn.co/image/e4c7b06c20c17156e46bbe9a71eb0703281cf345",
						},
					},
					Music: &extract.Music{
						Musician: []string{
							"http://open.spotify.com/artist/1dfeR4HaWDbWqFHLkxsg1d",
						},
						Song: []extract.MusicSong{
							{
								URL:   "http://open.spotify.com/track/0pfHfdUNVwlXA0WDXznm2C",
								Disc:  1,
								Track: 1,
							},
							{
								URL:   "http://open.spotify.com/track/2aSFLiDPreOVP6KHiWk4lF",
								Disc:  1,
								Track: 2,
							},
						},
						ReleaseDate: "2011-04-19",
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-08-opengraph-music-playlist",
			url:     fmt.Sprintf("%s/test-08-opengraph-music-playlist.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `music.playlist`,
					Title:    `on repeat`,
					URL:      `http://open.spotify.com/user/austinhaugen/playlist/1a8444uyNXVOpwtFdgakhv`,
					SiteName: "Spotify",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "http://o.scdn.co/300/756df3afcb3d14cb362448b68ed2f5506479f313",
						},
					},
					Music: &extract.Music{
						Creator: []string{
							"http://open.spotify.com/user/austinhaugen",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:     `music.playlist`,
					Title:    `on repeat`,
					URL:      `http://open.spotify.com/user/austinhaugen/playlist/1a8444uyNXVOpwtFdgakhv`,
					SiteName: "Spotify",
					OpenGraphImage: []extract.OpenGraphImage{
						{
							URL: "http://o.scdn.co/300/756df3afcb3d14cb362448b68ed2f5506479f313",
						},
					},
					Music: &extract.Music{
						Creator: []string{
							"http://open.spotify.com/user/austinhaugen",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-09-opengraph-video-movie",
			url:     fmt.Sprintf("%s/test-09-opengraph-video-movie.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `video.movie`,
					Title:    `OpenGraph Video Movie Title`,
					URL:      `https://www.example.com/videos/video-movie-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Actor: []extract.VideoActor{
							{
								URL:  "https://www.example.com/actors/@firstnameA-lastnameA",
								Role: "ant",
							},
							{
								URL:  "https://www.example.com/actors/@firstnameB-lastnameB",
								Role: "bear",
							},
						},
						Director: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Writer: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Duration:    42,
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:     `video.movie`,
					Title:    `OpenGraph Video Movie Title`,
					URL:      `https://www.example.com/videos/video-movie-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Actor: []extract.VideoActor{
							{
								URL:  "https://www.example.com/actors/@firstnameA-lastnameA",
								Role: "ant",
							},
							{
								URL:  "https://www.example.com/actors/@firstnameB-lastnameB",
								Role: "bear",
							},
						},
						Director: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Writer: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Duration:    42,
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-10-opengraph-video-episode",
			url:     fmt.Sprintf("%s/test-10-opengraph-video-episode.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `video.episode`,
					Title:    `OpenGraph Video Episode Title`,
					URL:      `https://www.example.com/videos/video-episode-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Actor: []extract.VideoActor{
							{
								URL:  "https://www.example.com/actors/@firstnameA-lastnameA",
								Role: "ant",
							},
							{
								URL:  "https://www.example.com/actors/@firstnameB-lastnameB",
								Role: "bear",
							},
						},
						Director: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Writer: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Duration:    42,
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						Tag: []string{
							"tag A",
							"tag B",
						},
						Series: "Video Series",
					},
				},
				"xcards": &extract.XCards{
					Type:     `video.episode`,
					Title:    `OpenGraph Video Episode Title`,
					URL:      `https://www.example.com/videos/video-episode-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Actor: []extract.VideoActor{
							{
								URL:  "https://www.example.com/actors/@firstnameA-lastnameA",
								Role: "ant",
							},
							{
								URL:  "https://www.example.com/actors/@firstnameB-lastnameB",
								Role: "bear",
							},
						},
						Director: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Writer: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Duration:    42,
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						Tag: []string{
							"tag A",
							"tag B",
						},
						Series: "Video Series",
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-11-opengraph-article",
			url:     fmt.Sprintf("%s/test-11-opengraph-article.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `article`,
					Title:    `OpenGraph Article Title`,
					URL:      `https://www.example.com/article/article-title`,
					SiteName: "SiteName",
					Article: &extract.Article{
						PublishedTime:  time.Date(2024, 10, 01, 0, 0, 0, 0, time.UTC),
						ModifiedTime:   time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						ExpirationTime: time.Date(2024, 11, 01, 0, 0, 0, 0, time.UTC),
						Author: []string{
							"https://www.example.com/profileAuthorA.html",
							"https://www.example.com/profileAuthorB.html",
						},
						Section: "Front page",
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:     `article`,
					Title:    `OpenGraph Article Title`,
					URL:      `https://www.example.com/article/article-title`,
					SiteName: "SiteName",
					Article: &extract.Article{
						PublishedTime:  time.Date(2024, 10, 01, 0, 0, 0, 0, time.UTC),
						ModifiedTime:   time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						ExpirationTime: time.Date(2024, 11, 01, 0, 0, 0, 0, time.UTC),
						Author: []string{
							"https://www.example.com/profileAuthorA.html",
							"https://www.example.com/profileAuthorB.html",
						},
						Section: "Front page",
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-12-opengraph-book",
			url:     fmt.Sprintf("%s/test-12-opengraph-book.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `book`,
					Title:    `OpenGraph Book Title`,
					URL:      `https://www.example.com/book/book-title`,
					SiteName: "SiteName",
					Book: &extract.Book{
						Author: []string{
							"https://www.example.com/profileAuthorA.html",
							"https://www.example.com/profileAuthorB.html",
						},
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						ISBN:        "9871234567890",
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"xcards": &extract.XCards{
					Type:     `book`,
					Title:    `OpenGraph Book Title`,
					URL:      `https://www.example.com/book/book-title`,
					SiteName: "SiteName",
					Book: &extract.Book{
						Author: []string{
							"https://www.example.com/profileAuthorA.html",
							"https://www.example.com/profileAuthorB.html",
						},
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						ISBN:        "9871234567890",
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-13-opengraph-profile",
			url:     fmt.Sprintf("%s/test-13-opengraph-profile.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `profile`,
					Title:    `OpenGraph Profile Title`,
					URL:      `https://www.example.com/profiles/profile-title`,
					SiteName: "SiteName",
					Profile: &extract.Profile{
						FirstName: "John",
						LastName:  "Doe",
						Username:  "johndoe",
						Gender:    "male",
					},
				},
				"xcards": &extract.XCards{
					Type:     `profile`,
					Title:    `OpenGraph Profile Title`,
					URL:      `https://www.example.com/profiles/profile-title`,
					SiteName: "SiteName",
					Profile: &extract.Profile{
						FirstName: "John",
						LastName:  "Doe",
						Username:  "johndoe",
						Gender:    "male",
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-14-opengraph-errors",
			url:     fmt.Sprintf("%s/test-14-opengraph-errors.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Type:     `video.movie`,
					Title:    `OpenGraph Errors Title`,
					URL:      `https://www.example.com/videos/video-movie-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Duration:    0,
						ReleaseDate: time.Time{},
					},
				},
				"xcards": &extract.XCards{
					Type:     `video.movie`,
					Title:    `OpenGraph Errors Title`,
					URL:      `https://www.example.com/videos/video-movie-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Duration:    0,
						ReleaseDate: time.Time{},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-15-xcards-minimal",
			url:     fmt.Sprintf("%s/test-15-xcards-minimal.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Card:    "summary",
					Site:    "@examplesite",
					Creator: "@creator",
					Type:    `website`,
					Title:   `go-microdata-extract`,
					URL:     `https://github.com/aafeher/go-microdata-extract`,
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-16-xcards-optional",
			url:     fmt.Sprintf("%s/test-16-xcards-optional.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Card:        "summary",
					Site:        "@examplesite",
					Creator:     "@creator",
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `X Cards with optional metadata`,
					Determiner:  "the",
					XCardsImage: []extract.XCardsImage{
						{
							URL: "https://picsum.photos/200/300",
						},
						{
							URL: "https://picsum.photos/210/310",
						},
					},
					Locale: "en_GB",
					LocaleAlternate: []string{
						"hu_HU",
						"fr_FR",
					},
					SiteName: "go-microdata-extract",
					XCardsAudio: []extract.XCardsAudio{
						{
							URL: "https://example.com/bond/theme.mp3",
						},
					},
					XCardsVideo: []extract.XCardsVideo{
						{
							URL: "https://example.com/bond/trailer.swf",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-17-xcards-image",
			url:     fmt.Sprintf("%s/test-17-xcards-image.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `X Cards with image`,
					XCardsImage: []extract.XCardsImage{
						{
							URL:   "",
							Width: 1200,
						},
						{
							URL: "https://picsum.photos/200/300",
						},
						{
							URL:       "https://picsum.photos/210/310",
							SecureURL: "https://picsum.photos/210/310",
							Type:      "image/jpeg",
							Width:     210,
							Height:    310,
							Alt:       "image for testing",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-18-xcards-video",
			url:     fmt.Sprintf("%s/test-18-xcards-video.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `X Cards with video`,
					XCardsVideo: []extract.XCardsVideo{
						{
							URL: "https://example.com/movie.mp4",
						},
						{
							URL:       "https://example.com/movie2.mp4",
							SecureURL: "https://secure.example.com/movie2.mp4",
							Type:      "video/mp4",
							Width:     400,
							Height:    300,
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-19-xcards-audio",
			url:     fmt.Sprintf("%s/test-19-xcards-audio.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:        `website`,
					Title:       `go-microdata-extract`,
					URL:         `https://github.com/aafeher/go-microdata-extract`,
					Description: `X Cards with audio`,
					XCardsAudio: []extract.XCardsAudio{
						{
							URL: "https://example.com/sound.mp3",
						},
						{
							URL:       "https://example.com/sound2.mp3",
							SecureURL: "https://secure.example.com/sound2.mp3",
							Type:      "audio/mpeg",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-20-xcards-music-song",
			url:     fmt.Sprintf("%s/test-20-xcards-music-song.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `music.song`,
					Title:    `Under Pressure`,
					URL:      `http://open.spotify.com/track/2aSFLiDPreOVP6KHiWk4lF`,
					SiteName: "Spotify",
					XCardsImage: []extract.XCardsImage{
						{
							URL: "http://o.scdn.co/image/e4c7b06c20c17156e46bbe9a71eb0703281cf345",
						},
					},
					Music: &extract.Music{
						Album:      "http://open.spotify.com/album/7rq68qYz66mNdPfidhIEFa",
						AlbumDisc:  1,
						AlbumTrack: 2,
						Duration:   236,
						Musician: []string{
							"http://open.spotify.com/artist/1dfeR4HaWDbWqFHLkxsg1d",
							"http://open.spotify.com/artist/0oSGxfWSnnOXhD2fKuz2Gy",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-21-xcards-music-album",
			url:     fmt.Sprintf("%s/test-21-xcards-music-album.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:        `music.album`,
					Title:       `Greatest Hits II`,
					URL:         `http://open.spotify.com/album/7rq68qYz66mNdPfidhIEFa`,
					Description: `Greatest Hits II, an album by Queen on Spotify.`,
					SiteName:    "Spotify",
					XCardsImage: []extract.XCardsImage{
						{
							URL: "http://o.scdn.co/image/e4c7b06c20c17156e46bbe9a71eb0703281cf345",
						},
					},
					Music: &extract.Music{
						Musician: []string{
							"http://open.spotify.com/artist/1dfeR4HaWDbWqFHLkxsg1d",
						},
						Song: []extract.MusicSong{
							{
								URL:   "http://open.spotify.com/track/0pfHfdUNVwlXA0WDXznm2C",
								Disc:  1,
								Track: 1,
							},
							{
								URL:   "http://open.spotify.com/track/2aSFLiDPreOVP6KHiWk4lF",
								Disc:  1,
								Track: 2,
							},
						},
						ReleaseDate: "2011-04-19",
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-22-xcards-music-playlist",
			url:     fmt.Sprintf("%s/test-22-xcards-music-playlist.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `music.playlist`,
					Title:    `on repeat`,
					URL:      `http://open.spotify.com/user/austinhaugen/playlist/1a8444uyNXVOpwtFdgakhv`,
					SiteName: "Spotify",
					XCardsImage: []extract.XCardsImage{
						{
							URL: "http://o.scdn.co/300/756df3afcb3d14cb362448b68ed2f5506479f313",
						},
					},
					Music: &extract.Music{
						Creator: []string{
							"http://open.spotify.com/user/austinhaugen",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-23-xcards-video-movie",
			url:     fmt.Sprintf("%s/test-23-xcards-video-movie.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `video.movie`,
					Title:    `X Cards Video Movie Title`,
					URL:      `https://www.example.com/videos/video-movie-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Actor: []extract.VideoActor{
							{
								URL:  "https://www.example.com/actors/@firstnameA-lastnameA",
								Role: "ant",
							},
							{
								URL:  "https://www.example.com/actors/@firstnameB-lastnameB",
								Role: "bear",
							},
						},
						Director: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Writer: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Duration:    42,
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-24-xcards-video-episode",
			url:     fmt.Sprintf("%s/test-24-xcards-video-episode.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `video.episode`,
					Title:    `X Cards Video Episode Title`,
					URL:      `https://www.example.com/videos/video-episode-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Actor: []extract.VideoActor{
							{
								URL:  "https://www.example.com/actors/@firstnameA-lastnameA",
								Role: "ant",
							},
							{
								URL:  "https://www.example.com/actors/@firstnameB-lastnameB",
								Role: "bear",
							},
						},
						Director: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Writer: []string{
							"https://www.example.com/actors/@firstnameA-lastnameA",
							"https://www.example.com/actors/@firstnameB-lastnameB",
						},
						Duration:    42,
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						Tag: []string{
							"tag A",
							"tag B",
						},
						Series: "Video Series",
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-25-xcards-article",
			url:     fmt.Sprintf("%s/test-25-xcards-article.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `article`,
					Title:    `X Cards Article Title`,
					URL:      `https://www.example.com/article/article-title`,
					SiteName: "SiteName",
					Article: &extract.Article{
						PublishedTime:  time.Date(2024, 10, 01, 0, 0, 0, 0, time.UTC),
						ModifiedTime:   time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						ExpirationTime: time.Date(2024, 11, 01, 0, 0, 0, 0, time.UTC),
						Author: []string{
							"https://www.example.com/profileAuthorA.html",
							"https://www.example.com/profileAuthorB.html",
						},
						Section: "Front page",
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-26-xcards-book",
			url:     fmt.Sprintf("%s/test-26-xcards-book.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `book`,
					Title:    `X Cards Book Title`,
					URL:      `https://www.example.com/book/book-title`,
					SiteName: "SiteName",
					Book: &extract.Book{
						Author: []string{
							"https://www.example.com/profileAuthorA.html",
							"https://www.example.com/profileAuthorB.html",
						},
						ReleaseDate: time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC),
						ISBN:        "9871234567890",
						Tag: []string{
							"tag A",
							"tag B",
						},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-27-xcards-profile",
			url:     fmt.Sprintf("%s/test-27-xcards-profile.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `profile`,
					Title:    `X Cards Profile Title`,
					URL:      `https://www.example.com/profiles/profile-title`,
					SiteName: "SiteName",
					Profile: &extract.Profile{
						FirstName: "John",
						LastName:  "Doe",
						Username:  "johndoe",
						Gender:    "male",
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-28-xcards-errors",
			url:     fmt.Sprintf("%s/test-28-xcards-errors.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards": &extract.XCards{
					Type:     `video.movie`,
					Title:    `X Cards Errors Title`,
					URL:      `https://www.example.com/videos/video-movie-title`,
					SiteName: "SiteName",
					Video: &extract.Video{
						Duration:    0,
						ReleaseDate: time.Time{},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-29-ldjson-object",
			url:     fmt.Sprintf("%s/test-29-ldjson-object.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld": []map[string]any{
					{
						"@context": "https://schema.org",
						"address": map[string]any{
							"@type":           "PostalAddress",
							"addressLocality": "Colorado Springs",
							"addressRegion":   "CO",
							"postalCode":      "80840",
							"streetAddress":   "100 Main Street",
						},
						"email":       "info@example.com",
						"jobTitle":    "Research Assistant",
						"image":       "janedoe.jpg",
						"name":        "Jane Doe",
						"alumniOf":    "Dartmouth",
						"birthPlace":  "Philadelphia, PA",
						"birthDate":   "1979-10-12",
						"height":      "72 inches",
						"gender":      "female",
						"memberOf":    "Republican Party",
						"nationality": "Albanian",
						"telephone":   "(123) 456-6789",
						"url":         "http://www.example.com",
						"@type":       "Person",
						"colleague": []any{
							"http://www.example.com/JohnColleague.html",
							"http://www.example.com/JameColleague.html",
						},
						"sameAs": []any{
							"https://www.facebook.com/",
							"https://www.linkedin.com/",
							"http://twitter.com/",
							"http://instagram.com/",
							"https://plus.google.com/",
						},
					},
				},
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-30-ldjson-array",
			url:     fmt.Sprintf("%s/test-30-ldjson-array.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld": []map[string]any{
					{
						"@context": "https://schema.org",
						"address": map[string]any{
							"@type":           "PostalAddress",
							"addressLocality": "Colorado Springs",
							"addressRegion":   "CO",
							"postalCode":      "80840",
							"streetAddress":   "100 Main Street",
						},
						"email":       "info@example.com",
						"jobTitle":    "Research Assistant",
						"image":       "janedoe.jpg",
						"name":        "Jane Doe",
						"alumniOf":    "Dartmouth",
						"birthPlace":  "Philadelphia, PA",
						"birthDate":   "1979-10-12",
						"height":      "72 inches",
						"gender":      "female",
						"memberOf":    "Republican Party",
						"nationality": "Albanian",
						"telephone":   "(123) 456-6789",
						"url":         "http://www.example.com",
						"@type":       "Person",
						"colleague": []any{
							"http://www.example.com/JohnColleague.html",
							"http://www.example.com/JameColleague.html",
						},
						"sameAs": []any{
							"https://www.facebook.com/",
							"https://www.linkedin.com/",
							"http://twitter.com/",
							"http://instagram.com/",
							"https://plus.google.com/",
						},
					},
				},
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-31-ldjson-multiple-objects",
			url:     fmt.Sprintf("%s/test-31-ldjson-multiple-objects.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld": []map[string]any{
					{
						"@context": "https://schema.org",
						"name":     "John Doe",
						"@type":    "Person",
					},
					{
						"@context": "https://schema.org",
						"name":     "Jane Doe",
						"@type":    "Person",
					},
				},
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-32-ldjson-errors",
			url:     fmt.Sprintf("%s/test-32-ldjson-errors.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":    nil,
				"xcards":       nil,
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: []error{
				&ParseError{Syntax: SyntaxJSONLD, Err: func() error {
					var jsonData []map[string]any
					jsonLD := `[
        {
            "@context": "https://schema.org",
            "@type": "Person",
            "name": "John Doe",
        #}
    ]`
					if err := json.Unmarshal([]byte(jsonLD), &jsonData); err != nil {
						return err
					}
					return nil
				}()},
				&ParseError{Syntax: SyntaxJSONLD, Err: func() error {
					var jsonData []map[string]any
					jsonLD := `{
        "@context": "https://schema.org",
        "@type": "Person",
        "name": "John Doe",
    }]`
					if err := json.Unmarshal([]byte(jsonLD), &jsonData); err != nil {
						return err
					}
					return nil
				}()},
			},
		},
		{
			name:    "test-33-w3cmicrodata-simple",
			url:     fmt.Sprintf("%s/test-33-w3cmicrodata-simple.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem{
					{
						Type: "https://schema.org/SoftwareApplication",
						Properties: map[string]any{
							"name":                "Angry Birds",
							"operatingSystem":     "ANDROID",
							"applicationCategory": "",
							"aggregateRating": &extract.MicrodataItem{
								Type: "https://schema.org/AggregateRating",
								ID:   nil,
								Properties: map[string]any{
									"ratingValue": "4.6",
									"ratingCount": "8864",
								},
							},
							"offers": &extract.MicrodataItem{
								Type: "https://schema.org/Offer",
								ID:   nil,
								Properties: map[string]any{
									"price":         "1.00",
									"priceCurrency": "USD",
								},
							},
						},
					},
				},
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-34-w3cmicrodata-extended",
			url:     fmt.Sprintf("%s/test-34-w3cmicrodata-extended.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem{
					{
						Type: "https://schema.org/SoftwareApplication",
						Properties: map[string]any{
							"name":                "Angry Birds",
							"operatingSystem":     "ANDROID",
							"downloadUrl":         fmt.Sprintf("%s/download", server.URL),
							"applicationCategory": "",
							"aggregateRating": &extract.MicrodataItem{
								Type: "https://schema.org/AggregateRating",
								ID:   nil,
								Properties: map[string]any{
									"ratingValue": "4.6",
									"ratingCount": "8864",
								},
							},
							"offers": &extract.MicrodataItem{
								Type: "https://schema.org/Offer",
								ID:   nil,
								Properties: map[string]any{
									"price":         "1.00",
									"priceCurrency": "USD",
								},
							},
						},
					},
				},
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-35-w3cmicrodata-book",
			url:     fmt.Sprintf("%s/test-35-w3cmicrodata-book.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem{
					{
						ID: pointerOfString("urn:isbn:0-374-22848-5\u003c"),
						Properties: map[string]any{
							"author":        "Jonathan C Slaght",
							"datePublished": "2020-08-04",
							"title":         "Owls of the Eastern Ice",
							"discussionUrl": "http://www.example.com/book/discussion",
						},
						Type: "https://schema.org/Book",
					},
				},
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-36-w3cmicrodata-organization",
			url:     fmt.Sprintf("%s/test-36-w3cmicrodata-organization.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem{
					{
						ID: pointerOfString("http://example.com/org/1"),
						Properties: map[string]any{
							"employee": &extract.MicrodataItem{
								Type: "http://schema.org/Person",
								ID:   pointerOfString("http://example.com/person/1"),
								Properties: map[string]any{
									"name": "John Doe",
								},
							},
							"name": "Example Organization",
						},
						Type: "http://schema.org/Organization",
					},
				},
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-37-w3cmicrodata-product",
			url:     fmt.Sprintf("%s/test-37-w3cmicrodata-product.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem{
					{
						Type: "http://schema.org/Product",
						Properties: map[string]any{
							"aggregateRating": &extract.MicrodataItem{
								Type: "http://schema.org/AggregateRating",
								Properties: map[string]any{
									"ratingValue": "3.5",
									"reviewCount": "11",
								},
							},
							"name":       "Panasonic White 60L Refrigerator",
							"product-id": "9678AOU879",
						},
					},
				},
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-38-w3cmicrodata-multiple-itemprop",
			url:     fmt.Sprintf("%s/test-38-w3cmicrodata-multiple-itemprop.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem{
					{
						Properties: map[string]any{
							"flavor": []any{
								"Lemon sorbet",
								"Apricot sorbet",
							},
							"color": []any{
								"yellow",
								"green",
								"purple",
							},
						},
					},
				},
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-39-rdfa-basic",
			url:     fmt.Sprintf("%s/test-39-rdfa-basic.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa": []extract.RDFaItem{
					{
						Vocab: "https://schema.org/",
						Type:  "https://schema.org/Person",
						Properties: map[string]any{
							"https://schema.org/name":      "Jane Doe",
							"https://schema.org/birthDate": "1979-01-01",
							"https://schema.org/deathDate": "2050-01-01",
							"https://schema.org/url":       "https://example.com/janedoe",
							"https://schema.org/image":     "https://example.com/janedoe.jpg",
							"https://schema.org/sameAs":    "https://dbpedia.org/page/Jane_Doe",
							"https://schema.org/jobTitle":  "Engineer",
						},
					},
				},
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-40-rdfa-nested",
			url:     fmt.Sprintf("%s/test-40-rdfa-nested.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa": []extract.RDFaItem{
					{
						Vocab: "https://schema.org/",
						Type:  "https://schema.org/Person",
						About: pointerOfString("https://example.com/person/1"),
						Properties: map[string]any{
							"https://schema.org/name": "Jane Doe",
							"https://schema.org/address": &extract.RDFaItem{
								Vocab: "https://schema.org/",
								Type:  "https://schema.org/PostalAddress",
								Properties: map[string]any{
									"https://schema.org/streetAddress":   "123 Main St",
									"https://schema.org/addressLocality": "Springfield",
								},
							},
						},
					},
				},
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-41-rdfa-prefix",
			url:     fmt.Sprintf("%s/test-41-rdfa-prefix.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa": []extract.RDFaItem{
					{
						Type: "https://schema.org/Organization",
						Properties: map[string]any{
							"https://schema.org/name": "Example Corp",
							"https://schema.org/url":  "https://example.com",
							"unknown:prop":            "Value",
						},
					},
				},
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-42-rdfa-multiple",
			url:     fmt.Sprintf("%s/test-42-rdfa-multiple.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa": []extract.RDFaItem{
					{
						Vocab:    "https://schema.org/",
						Type:     "https://schema.org/Person",
						Resource: pointerOfString("https://example.com/person/1"),
						Properties: map[string]any{
							"https://schema.org/name": "Alice",
						},
					},
					{
						Vocab: "https://schema.org/",
						Type:  "https://schema.org/Person",
						Properties: map[string]any{
							"https://schema.org/name": "Bob",
						},
					},
					{
						Type: "https://schema.org/Event",
						Properties: map[string]any{
							"name": "Tech Conference",
						},
					},
					{
						Type: "http://schema.org/Thing",
						Properties: map[string]any{
							"name": "Something",
						},
					},
				},
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-43-rdfa-sibling",
			url:     fmt.Sprintf("%s/test-43-rdfa-sibling.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa": []extract.RDFaItem{
					{
						Vocab: "https://schema.org/",
						Type:  "https://schema.org/Article",
						Properties: map[string]any{
							"https://schema.org/headline": "My Article",
						},
					},
					{
						Vocab: "https://schema.org/",
						Type:  "https://schema.org/Organization",
						Properties: map[string]any{
							"https://schema.org/name": "Publisher Co",
						},
					},
				},
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-44-rdfa-typeof-with-prop",
			url:     fmt.Sprintf("%s/test-44-rdfa-typeof-with-prop.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":    nil,
				"xcards":       nil,
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-45-dublincore-basic",
			url:     fmt.Sprintf("%s/test-45-dublincore-basic.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa":      []extract.RDFaItem(nil),
				"dublincore": &extract.DublinCoreItem{
					Properties: map[string]any{
						"dc.title":       "Example Page",
						"dc.creator":     "Jane Doe",
						"dc.subject":     "Technology",
						"dc.description": "An example page.",
						"dc.date":        "2026-01-01",
						"dc.language":    "en",
						"dc.identifier":  "https://example.com/page",
					},
				},
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-46-dublincore-dcterms",
			url:     fmt.Sprintf("%s/test-46-dublincore-dcterms.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa":      []extract.RDFaItem(nil),
				"dublincore": &extract.DublinCoreItem{
					Properties: map[string]any{
						"dcterms.title":    "Example Page",
						"dcterms.creator":  "Jane Doe",
						"dcterms.modified": "2026-01-01",
					},
				},
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-47-dublincore-multiple",
			url:     fmt.Sprintf("%s/test-47-dublincore-multiple.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": nil,
				"xcards":    nil,
				"json-ld":   []map[string]any(nil),
				"microdata": []extract.MicrodataItem(nil),
				"rdfa":      []extract.RDFaItem(nil),
				"dublincore": &extract.DublinCoreItem{
					Properties: map[string]any{
						"dc.title":   "Example Page",
						"dc.subject": []any{"Technology", "Science"},
						"dc.creator": []any{"Jane Doe", "John Smith"},
					},
				},
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-48-dublincore-errors",
			url:     fmt.Sprintf("%s/test-48-dublincore-errors.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":    nil,
				"xcards":       nil,
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-49-microformats-hcard",
			url:     fmt.Sprintf("%s/test-49-microformats-hcard.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":  nil,
				"xcards":     nil,
				"json-ld":    []map[string]any(nil),
				"microdata":  []extract.MicrodataItem(nil),
				"rdfa":       []extract.RDFaItem(nil),
				"dublincore": nil,
				"microformats": []extract.MicroformatItem{
					{
						Type: []string{"h-card"},
						Properties: map[string]any{
							"p-name":      "Jane Doe",
							"p-job-title": "Software Engineer",
							"u-url":       "https://example.com/janedoe",
							"u-email":     "mailto:jane@example.com",
							"u-photo":     "https://example.com/janedoe.jpg",
						},
					},
				},
			},
			errs: nil,
		},
		{
			name:    "test-50-microformats-hentry",
			url:     fmt.Sprintf("%s/test-50-microformats-hentry.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":  nil,
				"xcards":     nil,
				"json-ld":    []map[string]any(nil),
				"microdata":  []extract.MicrodataItem(nil),
				"rdfa":       []extract.RDFaItem(nil),
				"dublincore": nil,
				"microformats": []extract.MicroformatItem{
					{
						Type: []string{"h-entry"},
						Properties: map[string]any{
							"p-name":       "My Blog Post",
							"p-summary":    "A short summary of the post.",
							"dt-published": "2026-01-15T09:00:00Z",
							"u-url":        "https://example.com/posts/my-blog-post",
						},
					},
				},
			},
			errs: nil,
		},
		{
			name:    "test-51-microformats-nested",
			url:     fmt.Sprintf("%s/test-51-microformats-nested.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":  nil,
				"xcards":     nil,
				"json-ld":    []map[string]any(nil),
				"microdata":  []extract.MicrodataItem(nil),
				"rdfa":       []extract.RDFaItem(nil),
				"dublincore": nil,
				"microformats": []extract.MicroformatItem{
					{
						Type: []string{"h-entry"},
						Properties: map[string]any{
							"p-name": "My Article",
							"p-author": &extract.MicroformatItem{
								Type: []string{"h-card"},
								Properties: map[string]any{
									"p-name": "Jane Doe",
									"u-url":  "https://example.com/janedoe",
								},
							},
						},
					},
				},
			},
			errs: nil,
		},
		{
			name:    "test-52-microformats-errors",
			url:     fmt.Sprintf("%s/test-52-microformats-errors.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":    nil,
				"xcards":       nil,
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-53-microformats-extended",
			url:     fmt.Sprintf("%s/test-53-microformats-extended.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":  nil,
				"xcards":     nil,
				"json-ld":    []map[string]any(nil),
				"microdata":  []extract.MicrodataItem(nil),
				"rdfa":       []extract.RDFaItem(nil),
				"dublincore": nil,
				"microformats": []extract.MicroformatItem{
					{
						Type: []string{"h-feed"},
						Properties: map[string]any{
							"e-content":      "<p>Hello <b>world</b></p>",
							"p-country-name": "United States",
							"dt-start":       "2026-01-01",
							"p-icon":         "Icon",
							"u-syndication": &extract.MicroformatItem{
								Type: []string{"h-cite"},
								Properties: map[string]any{
									"p-name": "Syndicated Post",
								},
							},
						},
						Children: []*extract.MicroformatItem{
							{
								Type: []string{"h-entry"},
								Properties: map[string]any{
									"p-name": "Child Entry",
								},
							},
						},
					},
				},
			},
			errs: nil,
		},
		{
			name:    "test-54-microformats-urls",
			url:     fmt.Sprintf("%s/test-54-microformats-urls.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":  nil,
				"xcards":     nil,
				"json-ld":    []map[string]any(nil),
				"microdata":  []extract.MicrodataItem(nil),
				"rdfa":       []extract.RDFaItem(nil),
				"dublincore": nil,
				"microformats": []extract.MicroformatItem{
					{
						Type: []string{"h-entry"},
						Properties: map[string]any{
							"u-video":        "https://example.com/video.mp4",
							"u-data":         "https://example.com/data.pdf",
							"u-action":       "https://example.com/submit",
							"u-uid":          "https://example.com/uid/123",
							"p-count":        "42",
							"dt-updated":     "2026-06-01",
							"dt-end":         "2026-12-31",
							"dt-anniversary": "2026-01-01",
							"dt-reviewed": &extract.MicroformatItem{
								Type: []string{"h-cite"},
								Properties: map[string]any{
									"p-name": "Reviewed Item",
								},
							},
							"e-body": &extract.MicroformatItem{
								Type: []string{"h-cite"},
								Properties: map[string]any{
									"p-name": "Embedded Item",
								},
							},
						},
					},
				},
			},
			errs: nil,
		},
		{
			name:    "test-55-rdfa-errors",
			url:     fmt.Sprintf("%s/test-55-rdfa-errors.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph":    nil,
				"xcards":       nil,
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
		{
			name:    "test-56-opengraph-relative-urls",
			url:     fmt.Sprintf("%s/test-56-opengraph-relative-urls.html", server.URL),
			content: nil,
			err:     nil,
			extracted: map[Syntax]any{
				"opengraph": &extract.OpenGraph{
					Title: "Relative URL Test",
					Type:  "website",
					URL:   fmt.Sprintf("%s/about", server.URL),
					OpenGraphImage: []extract.OpenGraphImage{
						{URL: fmt.Sprintf("%s/images/photo.jpg", server.URL)},
					},
				},
				"xcards": &extract.XCards{
					Title: "Relative URL Test",
					Type:  "website",
					URL:   fmt.Sprintf("%s/about", server.URL),
					OpenGraphImage: []extract.OpenGraphImage{
						{URL: fmt.Sprintf("%s/images/photo.jpg", server.URL)},
					},
				},
				"json-ld":      []map[string]any(nil),
				"microdata":    []extract.MicrodataItem(nil),
				"rdfa":         []extract.RDFaItem(nil),
				"dublincore":   nil,
				"microformats": []extract.MicroformatItem(nil),
			},
			errs: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := New()
			e, err := e.Extract(context.Background(), test.url, test.content)
			if err != nil {
				if err.Error() != *test.err {
					t.Errorf("Unexpected error: %v", err)
				}
			}

			extracted := e.GetExtracted()

			if extracted == nil {
				t.Fatal("Expected no nil map, but got nil")
			}
			if e.url != test.url {
				t.Fatalf("Expected URL to be %s, but got %s", test.url, e.url)
			}

			if !reflect.DeepEqual(extracted, test.extracted) {
				extractedJSON, _ := json.MarshalIndent(extracted, "", "  ")
				testExtractedJSON, _ := json.MarshalIndent(test.extracted, "", "  ")
				_ = extractedJSON
				_ = testExtractedJSON
				t.Error("extracted is not equal to expected value")
			}
			if !reflect.DeepEqual(e.errs, test.errs) {
				t.Error("errs is not equal to expected value")
			}
		})
	}
}

func TestExtractor_setContent(t *testing.T) {
	server := testServer()
	defer server.Close()

	tests := []struct {
		name           string
		setup          func() *Extractor
		attrURLContent *string
		wantURLContent string
		wantErr        error
	}{
		{
			name: "setContent_with_urlContent",
			setup: func() *Extractor {
				return &Extractor{
					url: fmt.Sprintf("%s/example", server.URL),
				}
			},
			attrURLContent: pointerOfString("URL Content"),
			wantURLContent: "URL Content",
			wantErr:        nil,
		},
		{
			name: "setContent_without_urlContent",
			setup: func() *Extractor {
				return &Extractor{
					url: fmt.Sprintf("%s/example", server.URL),
					cfg: config{maxBodySize: defaultMaxBodySize},
				}
			},
			attrURLContent: nil,
			wantURLContent: "example content\n",
			wantErr:        nil,
		},
		{
			name: "setContent_without_urlContent_with_invalid_mainURL",
			setup: func() *Extractor {
				return &Extractor{
					url: fmt.Sprintf("%s/404", server.URL),
				}
			},
			attrURLContent: nil,
			wantURLContent: "",
			wantErr:        &FetchError{URL: fmt.Sprintf("%s/404", server.URL), Err: fmt.Errorf("received HTTP status 404")},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := test.setup()
			retURLContent, err := s.setContent(context.Background(), test.attrURLContent)
			if retURLContent != test.wantURLContent {
				t.Errorf("unexpected urlContent: got %v, want %v", retURLContent, test.wantURLContent)
			}
			if err != nil && test.wantErr != nil {
				if err.Error() != test.wantErr.Error() {
					t.Errorf("unexpected err: got %v, want %v", err, test.wantErr)
				}
			} else if err != nil && test.wantErr == nil {
				t.Errorf("unexpected err: got %v, want %v", err, test.wantErr)
			} else if err == nil && test.wantErr != nil {
				t.Errorf("unexpected err: got %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestExtractor_fetch(t *testing.T) {
	server := testServer()
	defer server.Close()

	e := Extractor{cfg: config{fetchTimeout: 3, maxBodySize: defaultMaxBodySize}}
	type fields struct {
		cfg config
	}
	tests := []struct {
		name    string
		fields  fields
		url     string
		wantErr bool
	}{
		{
			name:    "Empty URL",
			fields:  fields{e.cfg},
			url:     "",
			wantErr: true,
		},
		{
			name:    "Invalid URL",
			fields:  fields{e.cfg},
			url:     "https:bad_domain",
			wantErr: true,
		},
		{
			name:    "Non-http scheme javascript",
			fields:  fields{e.cfg},
			url:     "javascript:alert(1)",
			wantErr: true,
		},
		{
			name:    "Non-http scheme file",
			fields:  fields{e.cfg},
			url:     "file:///etc/passwd",
			wantErr: true,
		},
		{
			name:    "404 HTTP response",
			fields:  fields{e.cfg},
			url:     fmt.Sprintf("%s/404", server.URL),
			wantErr: true,
		},
		{
			name:    "Expected HTTP Response",
			fields:  fields{e.cfg},
			url:     fmt.Sprintf("%s/test-01-opengraph-minimal.html", server.URL),
			wantErr: false,
		},
		{
			name:    "Timeout URL",
			fields:  fields{config{fetchTimeout: 0, maxBodySize: defaultMaxBodySize}},
			url:     fmt.Sprintf("%s/test-01-opengraph-minimal.html", server.URL),
			wantErr: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := &Extractor{
				cfg: test.fields.cfg,
			}
			_, err := e.fetch(context.Background(), test.url)
			if (err != nil) != test.wantErr {
				t.Errorf("fetch() error = %v, wantErr %v", err, test.wantErr)
				return
			}
		})
	}
}

func TestExtractor_fetch_NewRequestError(t *testing.T) {
	e := New()

	_, err := e.fetch(context.Background(), "https://invalid host")
	if err == nil {
		t.Error("expected error for malformed URL but got none")
	}
}

func TestExtractor_fetch_IOCopyError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 1000; i++ {
			_, err := w.Write([]byte("Some content that will be interrupted"))
			if err != nil {
				return
			}
		}
		if hijacker, ok := w.(http.Hijacker); ok {
			conn, _, _ := hijacker.Hijack()
			err := conn.Close()
			if err != nil {
				return
			}
		}
	}))
	defer server.Close()

	e := New()
	e.SetFetchTimeout(1)

	_, err := e.fetch(context.Background(), server.URL)
	if err == nil {
		t.Error("expected io.Copy error but got none")
	}
}

func TestExtractor_GetExtracted(t *testing.T) {
	tests := []struct {
		name  string
		setup func() *Extractor
		want  map[Syntax]any
	}{
		{
			name: "extracted map initialized",
			setup: func() *Extractor {
				return &Extractor{
					extracted: map[Syntax]any{
						"key1": "value1",
						"key2": "value2",
					},
				}
			},
			want: map[Syntax]any{
				"key1": "value1",
				"key2": "value2",
			},
		},
		{
			name: "extracted map not initialized",
			setup: func() *Extractor {
				return &Extractor{}
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := tt.setup()
			if got := e.GetExtracted(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Extractor.GetExtracted() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExtractor_GetExtractedJSON(t *testing.T) {
	tests := []struct {
		name    string
		setup   func() *Extractor
		want    json.RawMessage
		wantErr bool
	}{
		{
			name: "extracted map initialized",
			setup: func() *Extractor {
				tmp := &Extractor{
					cfg: config{maxResultSize: extract.DefaultMaxResultSize},
					extracted: map[Syntax]any{
						"key1": "value1",
						"key2": "value2",
					},
				}
				return tmp
			},
			want: json.RawMessage(`{
  "key1": "value1",
  "key2": "value2"
}`),
			wantErr: false,
		},
		{
			name: "empty extracted map",
			setup: func() *Extractor {
				tmp := &Extractor{
					extracted: map[Syntax]any{},
				}
				return tmp
			},
			want:    json.RawMessage("{}"),
			wantErr: false,
		},
		{
			name: "nil extracted map",
			setup: func() *Extractor {
				return &Extractor{}
			},
			want:    json.RawMessage("null"),
			wantErr: false,
		},
		{
			name: "error",
			setup: func() *Extractor {
				return &Extractor{
					extracted: map[Syntax]any{
						"key1": struct {
							Channel chan int
							Name    string
						}{
							Channel: make(chan int),
							Name:    "John",
						},
					},
				}
			},
			want:    json.RawMessage(nil),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := tt.setup()
			if got := e.GetExtractedJSON(); !bytes.Equal(got, tt.want) {
				t.Errorf("Extractor.GetExtractedJSON() = %v, want %v", string(got), string(tt.want))
			}
			if len(e.errs) == 0 && tt.wantErr {
				t.Errorf("Extractor.GetExtractedJSON() error = %v, wantErr %v", e.errs, tt.wantErr)
			}
			if len(e.errs) > 0 && !tt.wantErr {
				t.Errorf("Extractor.GetExtractedJSON() error = %v, wantErr %v", e.errs, tt.wantErr)
			}
		})
	}
}

func TestExtractor_GetErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func() *Extractor
		want  []error
	}{
		{
			name: "nil errs",
			setup: func() *Extractor {
				return &Extractor{}
			},
			want: nil,
		},
		{
			name: "non-empty errs",
			setup: func() *Extractor {
				return &Extractor{
					errs: []error{
						&ParseError{Syntax: SyntaxJSONLD, Err: fmt.Errorf("bad json")},
					},
				}
			},
			want: []error{
				&ParseError{Syntax: SyntaxJSONLD, Err: fmt.Errorf("bad json")},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := tt.setup()
			if got := e.GetErrors(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Extractor.GetErrors() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDefaultSyntaxes(t *testing.T) {
	got := DefaultSyntaxes()
	if !reflect.DeepEqual(got, defaultSyntaxes) {
		t.Errorf("DefaultSyntaxes() = %v, want %v", got, defaultSyntaxes)
	}
	got[0] = "mutated"
	if defaultSyntaxes[0] == "mutated" {
		t.Error("DefaultSyntaxes() returned a reference to the internal slice, not a copy")
	}
}

func pointerOfString(str string) *string {
	return &str
}

func areSyntaxSlicesEqual(slice1, slice2 []Syntax) bool {
	if len(slice1) != len(slice2) {
		return false
	}

	for i := range slice1 {
		if slice1[i] != slice2[i] {
			return false
		}
	}

	return true
}

func TestConfigError_Error(t *testing.T) {
	ce := &ConfigError{Field: "fetchTimeout", Err: fmt.Errorf("must be greater than 0")}
	want := `config "fetchTimeout": must be greater than 0`
	if ce.Error() != want {
		t.Errorf("ConfigError.Error() = %q; want %q", ce.Error(), want)
	}
}

func TestConfigError_Unwrap(t *testing.T) {
	inner := fmt.Errorf("inner")
	ce := &ConfigError{Field: "maxBodySize", Err: inner}
	if !errors.Is(inner, ce.Unwrap()) {
		t.Errorf("ConfigError.Unwrap() = %v; want %v", ce.Unwrap(), inner)
	}
}

func TestExtractor_Extract_ConfigError_ZeroFetchTimeout(t *testing.T) {
	e := New()
	e.SetFetchTimeout(0)
	_, err := e.Extract(context.Background(), "http://example.com", nil)
	if err == nil {
		t.Fatal("expected ConfigError, got nil")
	}
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConfigError, got %T: %v", err, err)
	}
	if ce.Field != "fetchTimeout" {
		t.Errorf("Field = %q; want fetchTimeout", ce.Field)
	}
}

func TestExtractor_Extract_ConfigError_ZeroFetchTimeout_WithHTTPClient(t *testing.T) {
	server := testServer()
	defer server.Close()

	// fetchTimeout == 0 is allowed when a custom HTTP client is provided.
	e := New()
	e.SetFetchTimeout(0).SetHTTPClient(&http.Client{Timeout: 5 * time.Second})
	_, err := e.Extract(context.Background(), fmt.Sprintf("%s/test-01-opengraph-minimal.html", server.URL), nil)
	if err != nil {
		t.Fatalf("unexpected error with custom client and zero fetchTimeout: %v", err)
	}
}

func TestExtractor_Extract_ConfigError_NonPositiveMaxBodySize(t *testing.T) {
	for _, size := range []int64{0, -1, -1024} {
		e := New()
		e.SetMaxBodySize(size)
		_, err := e.Extract(context.Background(), "http://example.com", nil)
		if err == nil {
			t.Fatalf("size=%d: expected ConfigError, got nil", size)
		}
		var ce *ConfigError
		if !errors.As(err, &ce) {
			t.Fatalf("size=%d: expected *ConfigError, got %T: %v", size, err, err)
		}
		if ce.Field != "maxBodySize" {
			t.Errorf("size=%d: Field = %q; want maxBodySize", size, ce.Field)
		}
	}
}

func TestExtractor_Extract_ConfigError_NonPositiveMaxResultSize(t *testing.T) {
	for _, size := range []int64{0, -1} {
		_, err := New().SetMaxResultSize(size).Extract(context.Background(), "http://example.com", nil)
		var ce *ConfigError
		if !errors.As(err, &ce) || ce.Field != "maxResultSize" {
			t.Errorf("size=%d: error = %v, want a ConfigError for maxResultSize", size, err)
		}
	}
}

func TestFetchError_Error(t *testing.T) {
	fe := &FetchError{URL: "http://example.com", Err: fmt.Errorf("timeout")}
	want := `fetch "http://example.com": timeout`
	if fe.Error() != want {
		t.Errorf("FetchError.Error() = %q; want %q", fe.Error(), want)
	}
}

func TestFetchError_Unwrap(t *testing.T) {
	inner := fmt.Errorf("inner error")
	fe := &FetchError{URL: "http://example.com", Err: inner}
	if !errors.Is(inner, fe.Unwrap()) {
		t.Errorf("FetchError.Unwrap() = %v; want %v", fe.Unwrap(), inner)
	}
}

func TestParseError_Error(t *testing.T) {
	pe := &ParseError{Syntax: SyntaxOpenGraph, Err: fmt.Errorf("bad html")}
	want := `parse "opengraph": bad html`
	if pe.Error() != want {
		t.Errorf("ParseError.Error() = %q; want %q", pe.Error(), want)
	}
}

func TestParseError_Unwrap(t *testing.T) {
	inner := fmt.Errorf("inner parse error")
	pe := &ParseError{Syntax: SyntaxJSONLD, Err: inner}
	if !errors.Is(inner, pe.Unwrap()) {
		t.Errorf("ParseError.Unwrap() = %v; want %v", pe.Unwrap(), inner)
	}
}

func TestWrapParseErrors_Empty(t *testing.T) {
	if got := wrapParseErrors(SyntaxOpenGraph, nil); got != nil {
		t.Errorf("wrapParseErrors(nil) = %v; want nil", got)
	}
	if got := wrapParseErrors(SyntaxOpenGraph, []error{}); got != nil {
		t.Errorf("wrapParseErrors([]) = %v; want nil", got)
	}
}

func TestWrapParseErrors_NonEmpty(t *testing.T) {
	inner := fmt.Errorf("parse failure")
	wrapped := wrapParseErrors(SyntaxXCards, []error{inner})
	if len(wrapped) != 1 {
		t.Fatalf("expected 1 wrapped error, got %d", len(wrapped))
	}
	var pe *ParseError
	if !errors.As(wrapped[0], &pe) {
		t.Fatalf("expected *ParseError, got %T", wrapped[0])
	}
	if pe.Syntax != SyntaxXCards {
		t.Errorf("Syntax = %q; want %q", pe.Syntax, SyntaxXCards)
	}
	if !errors.Is(inner, pe.Err) {
		t.Errorf("Err = %v; want %v", pe.Err, inner)
	}
}

func TestExtractor_SetHTTPClient(t *testing.T) {
	e := New()
	if e.cfg.httpClient != nil {
		t.Fatal("expected nil httpClient by default")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	e.SetHTTPClient(client)
	if e.cfg.httpClient != client {
		t.Error("expected custom http.Client to be stored")
	}
}

func TestExtractor_fetch_WithCustomHTTPClient(t *testing.T) {
	server := testServer()
	defer server.Close()

	customClient := &http.Client{Timeout: 5 * time.Second}
	e := New()
	e.SetHTTPClient(customClient)

	content, err := e.fetch(context.Background(), fmt.Sprintf("%s/test-01-opengraph-minimal.html", server.URL))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(content) == 0 {
		t.Error("expected non-empty content from custom client fetch")
	}
}

func TestExtractor_Extract_ContextCanceled(t *testing.T) {
	server := testServer()
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	e := New()
	_, err := e.Extract(ctx, fmt.Sprintf("%s/test-01-opengraph-minimal.html", server.URL), nil)
	if err == nil {
		t.Fatal("expected error for cancelled context, got nil")
	}
	var fe *FetchError
	if !errors.As(err, &fe) {
		t.Errorf("expected *FetchError, got %T: %v", err, err)
	}
}

func TestExtractor_SetMaxBodySize(t *testing.T) {
	e := New()
	if e.cfg.maxBodySize != defaultMaxBodySize {
		t.Fatalf("expected default maxBodySize %d, got %d", defaultMaxBodySize, e.cfg.maxBodySize)
	}
	e.SetMaxBodySize(1024)
	if e.cfg.maxBodySize != 1024 {
		t.Errorf("expected maxBodySize 1024, got %d", e.cfg.maxBodySize)
	}
}

func TestExtractor_fetch_BodySizeLimitExceeded(t *testing.T) {
	const limit int64 = 100
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("x"), int(limit)+1))
	}))
	defer srv.Close()

	e := New()
	e.SetMaxBodySize(limit)
	_, err := e.fetch(context.Background(), srv.URL)
	if err == nil {
		t.Fatal("expected error when body exceeds limit, got nil")
	}
	var fe *FetchError
	if !errors.As(err, &fe) {
		t.Errorf("expected *FetchError, got %T: %v", err, err)
	}
}

func TestExtractor_GetSyntaxes(t *testing.T) {
	e := New()
	got := e.GetSyntaxes()
	if len(got) != len(defaultSyntaxes) {
		t.Fatalf("expected %d syntaxes, got %d", len(defaultSyntaxes), len(got))
	}
	// mutation of returned slice must not affect internal state
	got[0] = "tampered"
	if e.cfg.syntaxes[0] == "tampered" {
		t.Error("GetSyntaxes returned internal slice reference instead of a copy")
	}
}

func TestExtractor_GetUserAgent(t *testing.T) {
	e := New()
	if e.GetUserAgent() != e.cfg.userAgent {
		t.Errorf("expected %q, got %q", e.cfg.userAgent, e.GetUserAgent())
	}
	e.SetUserAgent("custom-agent")
	if e.GetUserAgent() != "custom-agent" {
		t.Errorf("expected custom-agent, got %q", e.GetUserAgent())
	}
}

func TestExtractor_GetFetchTimeout(t *testing.T) {
	e := New()
	if e.GetFetchTimeout() != e.cfg.fetchTimeout {
		t.Errorf("expected %d, got %d", e.cfg.fetchTimeout, e.GetFetchTimeout())
	}
	e.SetFetchTimeout(10)
	if e.GetFetchTimeout() != 10 {
		t.Errorf("expected 10, got %d", e.GetFetchTimeout())
	}
}

func TestExtractor_GetHTTPClient(t *testing.T) {
	e := New()
	if e.GetHTTPClient() != nil {
		t.Fatal("expected nil by default")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	e.SetHTTPClient(client)
	if e.GetHTTPClient() != client {
		t.Error("expected the custom client back")
	}
}

func TestExtractor_GetMaxBodySize(t *testing.T) {
	e := New()
	if e.GetMaxBodySize() != defaultMaxBodySize {
		t.Errorf("expected default %d, got %d", defaultMaxBodySize, e.GetMaxBodySize())
	}
	e.SetMaxBodySize(512)
	if e.GetMaxBodySize() != 512 {
		t.Errorf("expected 512, got %d", e.GetMaxBodySize())
	}
}

func TestExtractor_fetch_BodySizeLimitNotExceeded(t *testing.T) {
	const limit int64 = 100
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("x"), int(limit)))
	}))
	defer srv.Close()

	e := New()
	e.SetMaxBodySize(limit)
	body, err := e.fetch(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if int64(len(body)) != limit {
		t.Errorf("expected %d bytes, got %d", limit, len(body))
	}
}

// closeTrackingBody is a response body that records whether it was closed.
type closeTrackingBody struct {
	io.Reader
	closed bool
}

func (b *closeTrackingBody) Close() error {
	b.closed = true
	return nil
}

// roundTripFunc is an http.RoundTripper made of a function.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// TestExtractor_Extract_ClosesResponseBody checks that the body of a response is
// closed whether or not the response is accepted: a body left open keeps its
// connection from being reused or released.
func TestExtractor_Extract_ClosesResponseBody(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "status 200", status: http.StatusOK, body: "ok"},
		{name: "status 404", status: http.StatusNotFound, body: "no", wantErr: true},
		{name: "status 500", status: http.StatusInternalServerError, body: "no", wantErr: true},
		{name: "body over the limit", status: http.StatusOK, body: "more than ten bytes", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := &closeTrackingBody{Reader: strings.NewReader(tt.body)}
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tt.status, Body: body, Request: r}, nil
			})}

			_, err := New().SetHTTPClient(client).SetMaxBodySize(10).Extract(context.Background(), "https://example.com", nil)
			if (err != nil) != tt.wantErr {
				t.Errorf("Extract() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !body.closed {
				t.Error("response body was not closed")
			}
		})
	}
}

// TestExtractor_GetErrors_LastCallOnly checks that GetErrors returns the errors
// of the last Extract call only, whichever way the calls before it failed.
func TestExtractor_GetErrors_LastCallOnly(t *testing.T) {
	invalid := `<script type="application/ld+json">{invalid</script>`
	valid := `<script type="application/ld+json">{"@type":"Thing"}</script>`

	e := New().SetSyntaxes([]Syntax{SyntaxJSONLD})
	steps := []struct {
		name    string
		url     string
		content *string
		timeout uint8
		want    int
	}{
		{name: "parse error", url: "https://example.com", content: &invalid, timeout: 3, want: 1},
		{name: "parse error again", url: "https://example.com", content: &invalid, timeout: 3, want: 1},
		{name: "fetch error", url: "ftp://example.com", timeout: 3, want: 1},
		{name: "configuration error", url: "https://example.com", content: &valid, timeout: 0, want: 1},
		{name: "no error", url: "https://example.com", content: &valid, timeout: 3, want: 0},
	}

	var first []error
	for i, step := range steps {
		_, _ = e.SetFetchTimeout(step.timeout).Extract(context.Background(), step.url, step.content)
		if got := e.GetErrors(); len(got) != step.want {
			t.Errorf("%s: GetErrors() = %v, want %d error(s)", step.name, got, step.want)
		}
		if i == 0 {
			first = e.GetErrors()
		}
	}

	// A list returned earlier is the caller's to keep.
	var pe *ParseError
	if len(first) != 1 || !errors.As(first[0], &pe) {
		t.Errorf("errors of the first call changed to %v", first)
	}
}

// TestExtractor_GetExtracted_LastCallOnly checks that GetExtracted returns the
// results of the last Extract call only, so that the data of one page is not
// taken for that of another.
func TestExtractor_GetExtracted_LastCallOnly(t *testing.T) {
	page := `<meta property="og:title" content="A"><script type="application/ld+json">{"name":"A"}</script>`
	both := []Syntax{SyntaxOpenGraph, SyntaxJSONLD}

	tests := []struct {
		name     string
		url      string
		syntaxes []Syntax
		timeout  uint8
		content  *string
		want     []Syntax
	}{
		{name: "fetch error", url: "ftp://example.com", syntaxes: both, timeout: 3},
		{name: "configuration error", url: "https://example.com", syntaxes: both, timeout: 0, content: &page},
		{name: "fewer syntaxes", url: "https://example.com", syntaxes: []Syntax{SyntaxJSONLD}, timeout: 3, content: &page, want: []Syntax{SyntaxJSONLD}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New().SetSyntaxes(both).Extract(context.Background(), "https://example.com", &page)
			if err != nil {
				t.Fatal(err)
			}
			first := e.GetExtracted()

			_, _ = e.SetSyntaxes(tt.syntaxes).SetFetchTimeout(tt.timeout).Extract(context.Background(), tt.url, tt.content)
			got := e.GetExtracted()
			if len(got) != len(tt.want) {
				t.Errorf("GetExtracted() = %v, want results for %v only", got, tt.want)
			}
			for _, syntax := range tt.want {
				if got[syntax] == nil {
					t.Errorf("GetExtracted() has no result for %s", syntax)
				}
			}

			// Results returned earlier are the caller's to keep.
			if len(first) != len(both) {
				t.Errorf("results of the first call changed to %v", first)
			}
		})
	}
}
