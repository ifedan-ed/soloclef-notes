package errorrelay

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_errorreports/redact"
)

// A Sentry envelope (https://develop.sentry.dev/sdk/envelopes/) is a JSON
// header line, then items: each a JSON header line and a payload, either
// "length" bytes long or running to the end of its line. The clients build
// theirs by hand (the web's lib/error-reports, the app's lib/errors), and any
// Sentry SDK's would be taken the same way.

// maxItems bounds the work one envelope can ask for. A client sends one
// event per envelope; a few more leave room for what an SDK might add.
const maxItems = 10

var errNotAnEnvelope = errors.New("not a Sentry envelope")

// rewrite checks an envelope from a browser or a phone and returns the one
// that is forwarded: its header names the configured DSN (never the sender's
// placeholder), only its error events are kept, each scrubbed, and every
// event is filed under environment. events is how many were kept; zero means
// there is nothing to forward.
func rewrite(raw []byte, dsn, environment string) (out []byte, events int, err error) {
	headerLine, rest, _ := bytes.Cut(raw, []byte("\n"))
	header := map[string]json.RawMessage{}
	if err := json.Unmarshal(headerLine, &header); err != nil {
		return nil, 0, errNotAnEnvelope
	}
	// Only what the collector needs of the header is kept: a sender's DSN is
	// a placeholder, and "trace" (tracing is off) repeats its public key.
	kept := map[string]any{"dsn": dsn}
	if id, ok := header["event_id"]; ok {
		kept["event_id"] = id
	}
	if sentAt, ok := header["sent_at"]; ok {
		kept["sent_at"] = sentAt
	}

	var buffer bytes.Buffer
	head, _ := json.Marshal(kept)
	buffer.Write(head)
	buffer.WriteByte('\n')

	for items := 0; len(rest) > 0; items++ {
		var line []byte
		line, rest, _ = bytes.Cut(rest, []byte("\n"))
		if len(bytes.TrimSpace(line)) == 0 {
			continue // blank lines between items, and the final newline
		}
		if items >= maxItems {
			return nil, 0, errNotAnEnvelope
		}
		var item struct {
			Type   string `json:"type"`
			Length *int   `json:"length"`
		}
		if err := json.Unmarshal(line, &item); err != nil || item.Type == "" {
			return nil, 0, errNotAnEnvelope
		}
		var payload []byte
		if item.Length != nil {
			length := *item.Length
			if length < 0 || length > len(rest) {
				return nil, 0, errNotAnEnvelope
			}
			payload, rest = rest[:length], rest[length:]
			rest = bytes.TrimPrefix(rest, []byte("\n"))
		} else {
			payload, rest, _ = bytes.Cut(rest, []byte("\n"))
		}
		// Only error events go on. Sessions, client reports, attachments and
		// the rest are never sent by our clients; one that turns up anyway is
		// dropped rather than forwarded unread.
		if item.Type != "event" {
			continue
		}
		clean, err := scrubEvent(payload, environment)
		if err != nil {
			return nil, 0, errNotAnEnvelope
		}
		itemHead, _ := json.Marshal(map[string]any{"type": "event", "length": len(clean)})
		buffer.Write(itemHead)
		buffer.WriteByte('\n')
		buffer.Write(clean)
		buffer.WriteByte('\n')
		events++
	}
	return buffer.Bytes(), events, nil
}

// scrubEvent removes from one event whatever could name a person or carry a
// secret, whatever the sender put in: our clients send none of it, and this
// holds for a sender that is not our client too.
func scrubEvent(payload []byte, environment string) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber() // numbers go back exactly as they came
	var event map[string]any
	if err := decoder.Decode(&event); err != nil || event == nil {
		return nil, errNotAnEnvelope
	}
	delete(event, "user")
	// server_name is the device's own name on some platforms ("Ann's iPhone").
	delete(event, "server_name")
	// Free-form data a sender attached: nothing of ours sends it, and nothing
	// in it can be checked.
	delete(event, "extra")
	event["environment"] = environment
	// A browser SDK asks the collector to take the sender's address
	// ("infer_ip": "auto"). The sender is this server, so it would only store
	// ours; "never" says so plainly.
	if sdk, ok := event["sdk"].(map[string]any); ok {
		settings, _ := sdk["settings"].(map[string]any)
		if settings == nil {
			settings = map[string]any{}
		}
		settings["infer_ip"] = "never"
		sdk["settings"] = settings
	}

	if request, ok := event["request"].(map[string]any); ok {
		clean := map[string]any{}
		if address, ok := request["url"].(string); ok {
			clean["url"] = redact.URL(address)
		}
		// The browser and its version come from the User-Agent; every other
		// header (Cookie, Authorization, a Referer with its query) stays.
		if headers, ok := request["headers"].(map[string]any); ok {
			for name, value := range headers {
				if strings.EqualFold(name, "User-Agent") {
					clean["headers"] = map[string]any{"User-Agent": value}
				}
			}
		}
		event["request"] = clean
	}
	if contexts, ok := event["contexts"].(map[string]any); ok {
		delete(contexts, "user")
		if device, ok := contexts["device"].(map[string]any); ok {
			delete(device, "name") // the phone's own name
		}
	}
	if crumbs, ok := event["breadcrumbs"].(map[string]any); ok {
		event["breadcrumbs"] = crumbs["values"]
	}
	if list, ok := event["breadcrumbs"].([]any); ok {
		for _, entry := range list {
			if crumb, ok := entry.(map[string]any); ok {
				scrubCrumbData(crumb)
			}
		}
	}
	scrubFrames(event)

	out, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	// Last, the net over every string: queries, addresses and tokens
	// anywhere (an error message, a frame's file name).
	return []byte(redact.Text(string(out))), nil
}

// scrubCrumbData keeps a breadcrumb's facts (method, status, the address
// without its query) and drops anything else it carries, headers and bodies.
func scrubCrumbData(crumb map[string]any) {
	data, ok := crumb["data"].(map[string]any)
	if !ok {
		delete(crumb, "data")
		return
	}
	clean := map[string]any{}
	for _, key := range []string{"method", "status_code", "url", "from", "to"} {
		value, ok := data[key]
		if !ok {
			continue
		}
		if text, ok := value.(string); ok {
			value = redact.URL(text)
		}
		clean[key] = value
	}
	crumb["data"] = clean
}

// scrubFrames cuts the query off every frame's file (a script's address can
// carry one) and drops the variables a frame may hold.
func scrubFrames(event map[string]any) {
	exceptions, _ := event["exception"].(map[string]any)
	values, _ := exceptions["values"].([]any)
	for _, entry := range values {
		exception, _ := entry.(map[string]any)
		stack, _ := exception["stacktrace"].(map[string]any)
		frames, _ := stack["frames"].([]any)
		for _, f := range frames {
			frame, ok := f.(map[string]any)
			if !ok {
				continue
			}
			delete(frame, "vars")
			for _, key := range []string{"filename", "abs_path"} {
				if text, ok := frame[key].(string); ok {
					frame[key] = redact.URL(text)
				}
			}
		}
	}
}
