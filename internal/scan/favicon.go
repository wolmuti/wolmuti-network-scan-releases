package scan

import (
	"bytes"
	"context"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Icons are the ones that devices publish themselves, as a browser shows them
// on its tabs: the program contains no logo of other companies.

const maxIcon = 200 << 10

var (
	linkRe = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attrRe = regexp.MustCompile(`(?is)\b(rel|href)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

// iconLinks returns the addresses of the icons of a page, the best first. Only
// addresses on the device itself are kept, so that a page cannot make the
// program contact other hosts.
func iconLinks(page *url.URL, body []byte) []string {
	var touch, icons []string
	for _, tag := range linkRe.FindAll(body, 50) {
		rel, href := "", ""
		for _, m := range attrRe.FindAllSubmatch(tag, -1) {
			v := html.UnescapeString(string(m[2]) + string(m[3]) + string(m[4]))
			if strings.EqualFold(string(m[1]), "rel") {
				rel = strings.ToLower(v)
			} else {
				href = v
			}
		}
		u, ok := sameHost(page, href)
		switch {
		case !ok:
		case strings.HasPrefix(rel, "apple-touch-icon"): // larger and always opaque
			touch = append(touch, u)
		case rel == "icon" || rel == "shortcut icon":
			icons = append(icons, u)
		}
	}
	out := append(touch, icons...)
	if len(out) > 3 {
		out = out[:3]
	}
	if u, ok := sameHost(page, "/favicon.ico"); ok {
		addUnique(&out, u)
	}
	return out
}

func sameHost(base *url.URL, ref string) (string, bool) {
	r, err := url.Parse(strings.TrimSpace(ref))
	if err != nil || ref == "" {
		return "", false
	}
	u := base.ResolveReference(r)
	return u.String(), u.Hostname() == base.Hostname() && (u.Scheme == "http" || u.Scheme == "https")
}

// fetchIcon returns the first of the addresses that holds an image.
func fetchIcon(ctx context.Context, links []string) []byte {
	for _, l := range links {
		req, err := http.NewRequestWithContext(ctx, "GET", l, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "UniversalNetworkScan")
		res, err := probeClient.Do(req)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, maxIcon+1))
		res.Body.Close()
		if err == nil && res.StatusCode == http.StatusOK && len(b) <= maxIcon && ImageType(b) != "" {
			return b
		}
	}
	return nil
}

// ImageType recognises an image by its content, "" when it is not one.
func ImageType(b []byte) string {
	switch t := http.DetectContentType(b); t {
	case "image/png", "image/gif", "image/jpeg", "image/webp", "image/x-icon":
		return t
	}
	head := bytes.ToLower(b[:min(len(b), 1024)])
	if bytes.Contains(head, []byte("<svg")) && !bytes.Contains(head, []byte("<html")) {
		return "image/svg+xml"
	}
	return ""
}
