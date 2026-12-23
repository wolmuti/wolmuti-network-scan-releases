package scan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

const png = "\x89PNG\r\n\x1a\n rest"

func TestIconLinks(t *testing.T) {
	page, _ := url.Parse("https://10.0.0.1:8443/manage/")
	got := iconLinks(page, []byte(`<link rel="stylesheet" href="a.css"><LINK href='img/i.png?a=1&amp;b=2' rel='Shortcut Icon'>
		<link rel=icon href=https://evil.example/x.png><link rel="apple-touch-icon" sizes="180x180" href="/t.png"><link rel="mask-icon" href="m.svg">`))
	want := []string{"https://10.0.0.1:8443/t.png", "https://10.0.0.1:8443/manage/img/i.png?a=1&b=2", "https://10.0.0.1:8443/favicon.ico"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestFetchIcon(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page": // many devices answer any address with their login page
			w.Write([]byte("<html><svg></svg></html>"))
		case "/big":
			w.Write(append([]byte(png), make([]byte, maxIcon)...))
		case "/ok":
			w.Write([]byte(png))
		}
	}))
	defer s.Close()
	if b := fetchIcon(context.Background(), []string{s.URL + "/page", s.URL + "/big", s.URL + "/ok"}); string(b) != png {
		t.Errorf("%.20q", b)
	}
	if ImageType([]byte(`<?xml version="1.0"?><svg xmlns="x"/>`)) != "image/svg+xml" || ImageType([]byte("text")) != "" {
		t.Error("type")
	}
}
