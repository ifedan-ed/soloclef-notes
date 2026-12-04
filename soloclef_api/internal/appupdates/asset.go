package appupdates

import (
	"context"
	"net/http"
	"strconv"
)

// asset serves one file of an update, compressed as the phone accepts
// (Brotli, else gzip, else as it is; all made at publish), cached for a
// year: an asset's address is its hash, so it never changes.
func (routes Routes) asset(ctx context.Context, w http.ResponseWriter, hash, acceptEncoding string) {
	if !ValidHash(hash) {
		routes.refuse(ctx, w, http.StatusNotFound, "Not Found")
		return
	}
	enc := pickEncoding(acceptEncoding)
	ctype, body, ok, err := routes.Store.Asset(ctx, hash, enc)
	switch {
	case err != nil:
		routes.Logger.ErrorContext(ctx, "app updates: reading an asset", "hash", hash, "err", err)
		routes.refuse(ctx, w, http.StatusInternalServerError, "Internal Server Error")
		return
	case !ok:
		routes.refuse(ctx, w, http.StatusNotFound, "Not Found")
		return
	}
	hdr := w.Header()
	hdr.Set("Content-Type", ctype)
	hdr.Set("Cache-Control", "public, max-age=31536000, immutable")
	hdr.Set("Vary", "Accept-Encoding")
	if enc != EncIdentity {
		hdr.Set("Content-Encoding", enc)
	}
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
