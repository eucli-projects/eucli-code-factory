package domain

import "testing"

func TestMediaMIMEForPath(t *testing.T) {
	cases := []struct {
		path     string
		wantMIME string
		wantKind MediaKind
	}{
		{"assets/logo.png", "image/png", MediaImage},
		{"PHOTOS/IMG_01.JPG", "image/jpeg", MediaImage},
		{"a/b.jpeg", "image/jpeg", MediaImage},
		{"anim.webp", "image/webp", MediaImage},
		{"anim.gif", "image/gif", MediaImage},
		{"icon.svg", "image/svg+xml", MediaImage},
		{"favicon.ico", "image/x-icon", MediaImage},
		{"photo.avif", "image/avif", MediaImage},
		{"pic.bmp", "image/bmp", MediaImage},
		{"clips/demo.mp4", "video/mp4", MediaVideo},
		{"clips/demo.M4V", "video/mp4", MediaVideo},
		{"clips/demo.webm", "video/webm", MediaVideo},
		{"clips/demo.mov", "video/quicktime", MediaVideo},
		{"clips/demo.ogv", "video/ogg", MediaVideo},
		{"clips/demo.ogg", "video/ogg", MediaVideo},
		{"clips/demo.mkv", "video/x-matroska", MediaVideo},
		{"README.md", "application/octet-stream", MediaNone},
		{"Makefile", "application/octet-stream", MediaNone},
		{"archive.tar.gz", "application/octet-stream", MediaNone},
	}
	for _, tc := range cases {
		gotMIME, gotKind := MediaMIMEForPath(tc.path)
		if gotMIME != tc.wantMIME || gotKind != tc.wantKind {
			t.Errorf("MediaMIMEForPath(%q) = (%q, %q), want (%q, %q)", tc.path, gotMIME, gotKind, tc.wantMIME, tc.wantKind)
		}
	}
}
