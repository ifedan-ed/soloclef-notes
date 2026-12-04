package appupdates

import (
	"mime"
	"strconv"
	"strings"
)

// Response formats a manifest request can get (content negotiation).
const (
	formatNone = iota
	formatMultipart
	formatJSON
)

// negotiate picks the manifest's form from Accept by its q values;
// multipart wins a tie, since it is the one that can carry a directive.
// No Accept at all means anything (RFC 9110), so multipart.
func negotiate(accept string) int {
	if strings.TrimSpace(accept) == "" {
		return formatMultipart
	}
	bestQ, best := 0.0, formatNone
	for _, item := range strings.Split(accept, ",") {
		mt, params, err := mime.ParseMediaType(strings.TrimSpace(item))
		if err != nil {
			continue
		}
		q := 1.0
		if v, ok := params["q"]; ok {
			if q, err = strconv.ParseFloat(v, 64); err != nil {
				continue
			}
		}
		f := formatNone
		switch mt {
		case "multipart/mixed", "multipart/*", "*/*":
			f = formatMultipart
		case "application/expo+json", "application/json":
			f = formatJSON
		}
		if f == formatNone || q <= 0 {
			continue
		}
		if q > bestQ || (q == bestQ && f == formatMultipart) {
			bestQ, best = q, f
		}
	}
	return best
}

// pickEncoding reads Accept-Encoding: br, then gzip, each only if not
// refused with q=0. Both clients send "br, gzip" or "gzip" (OkHttp adds
// gzip by itself; NSURLSession sends br and gzip).
func pickEncoding(accept string) string {
	ok := map[string]bool{}
	for _, item := range strings.Split(accept, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(item), ";")
		name = strings.ToLower(strings.TrimSpace(name))
		q := 1.0
		if k, v, found := strings.Cut(strings.TrimSpace(params), "="); found && strings.TrimSpace(k) == "q" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				q = f
			}
		}
		if name != "" && q > 0 {
			ok[name] = true
		}
	}
	switch {
	case ok["br"]:
		return EncBrotli
	case ok["gzip"]:
		return EncGzip
	}
	return EncIdentity
}
