package appupdates

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

// manifest answers the update request of the spec. The phone names its
// platform, runtime and channel in headers; it gets the newest update or
// directive published for exactly those, or 204 when there is nothing new
// for it.
func (routes Routes) manifest(ctx context.Context, w http.ResponseWriter, header func(string) string) {
	hdr := w.Header()
	// The common response headers go on every answer, the 204 included:
	// the client reads expo-protocol-version to accept a 204 as "nothing
	// new" (FileDownloader.parseRemoteUpdateResponse). A manifest must
	// never be cached: the next one would be missed.
	hdr.Set("expo-protocol-version", ProtocolVersion)
	hdr.Set("expo-sfv-version", SFVVersion)
	hdr.Set("Cache-Control", "private, max-age=0")
	hdr.Set("Vary", "Accept, expo-platform, expo-runtime-version, expo-channel-name, expo-current-update-id, expo-embedded-update-id")

	if v := header("expo-protocol-version"); v != ProtocolVersion {
		// Version 0 clients (SDK 45 and older) and anything else: the spec
		// says 406 for a protocol this server does not answer.
		routes.refuse(ctx, w, http.StatusNotAcceptable, "this server speaks expo-protocol-version 1")
		return
	}
	platform := header("expo-platform")
	runtime := header("expo-runtime-version")
	// The channel is a request header the build carries (the release lanes
	// write it into the native config, as EAS Build did). There is no
	// default channel: a build that doesn't say which line it is on is a
	// build mistake, and guessing "production" would hand it updates made
	// for other builds.
	channel := header("expo-channel-name")
	switch {
	case !ValidPlatform(platform):
		routes.refuse(ctx, w, http.StatusBadRequest, "expo-platform must be ios or android")
		return
	case !ValidRuntime(runtime):
		routes.refuse(ctx, w, http.StatusBadRequest, "expo-runtime-version is missing or not printable")
		return
	case !ValidChannel(channel):
		routes.refuse(ctx, w, http.StatusBadRequest, "expo-channel-name is missing or not a channel name")
		return
	}
	format := negotiate(header("Accept"))
	if format == formatNone {
		routes.refuse(ctx, w, http.StatusNotAcceptable, "accept multipart/mixed, application/expo+json or application/json")
		return
	}

	current := strings.ToLower(header("expo-current-update-id"))
	embedded := strings.ToLower(header("expo-embedded-update-id"))
	// Recorded only for an installed build: expo-updates in a release build
	// always names the update built into it. A check by hand (curl) names
	// none, so it never makes a runtime look installed and never unlocks a
	// publish to it.
	if embedded != "" {
		if err := routes.Store.Asked(ctx, channel, platform, runtime); err != nil {
			// Only bookkeeping for `app-updates list` and publish's check;
			// the phone still gets its answer.
			routes.Logger.WarnContext(ctx, "app updates: could not record the runtime asked about", "err", err)
		}
	}
	row, ok, err := routes.Store.Latest(ctx, channel, platform, runtime)
	if err != nil {
		routes.Logger.ErrorContext(ctx, "app updates: reading the latest update", "err", err)
		routes.refuse(ctx, w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	switch {
	case !ok:
		// Nothing published for this build: it runs what it has.
		w.WriteHeader(http.StatusNoContent)
		return
	case row.Kind == KindUpdate && current == row.ID:
		// It runs this update already. A 204 instead of the same manifest
		// again saves the phone a download and a signature check.
		w.WriteHeader(http.StatusNoContent)
		return
	case row.Kind == KindRollback && current != "" && current == embedded:
		// Rolled back already: it runs the update built into the app.
		w.WriteHeader(http.StatusNoContent)
		return
	case row.Kind == KindRollback && format == formatJSON:
		// The plain JSON form carries a manifest only; the spec says 406
		// when what is due is a directive.
		routes.refuse(ctx, w, http.StatusNotAcceptable, "a directive is due: accept multipart/mixed")
		return
	}

	if format == formatJSON {
		// The manifest is the whole body; its signature goes in the
		// response headers instead of a part's.
		hdr.Set("Content-Type", "application/json; charset=utf-8")
		hdr.Set("expo-signature", row.Signature)
		hdr.Set("Content-Length", strconv.Itoa(len(row.Body)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(row.Body)
		return
	}

	name := "manifest"
	if row.Kind == KindRollback {
		name = "directive"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	// The part's header names are written as given: iOS reads
	// "expo-signature" with a case-sensitive key.
	part, err := mw.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="` + name + `"`},
		"Content-Type":        {"application/json; charset=utf-8"},
		"expo-signature":      {row.Signature},
	})
	if err == nil {
		// The exact signed bytes: the phone verifies the signature over the
		// part's body as received.
		_, err = part.Write(row.Body)
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		routes.Logger.ErrorContext(ctx, "app updates: writing the multipart answer", "err", err)
		routes.refuse(ctx, w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	hdr.Set("Content-Type", "multipart/mixed; boundary="+mw.Boundary())
	hdr.Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
