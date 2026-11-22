package browserbase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gorilla/websocket"
)

// browser is one connection to a session's browser over the Chrome
// DevTools Protocol: commands out, their answers and the browser's events
// back, on one WebSocket.
//
// It is used by one goroutine at a time (a call reads its pages one after
// another), so it needs no reader goroutine: a command is written, and
// messages are read until its answer comes, keeping the events met on the
// way for waitEvent. That keeps every read under the caller's context's
// deadline and leaves nothing running when the call is over.
type browser struct {
	conn   *websocket.Conn
	nextID int64
	// events are the events read while waiting for something else, by
	// session and method; waitEvent takes them from here first.
	events map[string]int
}

// cdpMessage is any message the browser sends.
type cdpMessage struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	SessionID string          `json:"sessionId"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// handshakeTimeout bounds opening the WebSocket; the call's context bounds
// it too.
const handshakeTimeout = 20 * time.Second

func dialBrowser(ctx context.Context, address string, readLimit int64) (*browser, error) {
	dialer := websocket.Dialer{HandshakeTimeout: handshakeTimeout}
	conn, response, err := dialer.DialContext(ctx, address, nil)
	if response != nil && response.Body != nil {
		response.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(readLimit)
	return &browser{conn: conn, events: map[string]int{}}, nil
}

func (b *browser) close() { _ = b.conn.Close() }

func eventKey(sessionID, method string) string { return sessionID + "\x00" + method }

// deadline puts ctx's deadline on the connection, so a browser that stops
// answering cannot hold a read past it.
func (b *browser) deadline(ctx context.Context) {
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Time{}
	}
	_ = b.conn.SetReadDeadline(deadline)
	_ = b.conn.SetWriteDeadline(deadline)
}

// call sends one command (to a tab's session, or to the browser with
// sessionID "") and decodes its answer into result (nil drops it).
func (b *browser) call(ctx context.Context, sessionID, method string, params any, result any) error {
	b.deadline(ctx)
	b.nextID++
	id := b.nextID
	message := map[string]any{"id": id, "method": method}
	if params != nil {
		message["params"] = params
	}
	if sessionID != "" {
		message["sessionId"] = sessionID
	}
	if err := b.conn.WriteJSON(message); err != nil {
		return b.failed(ctx, err)
	}
	for {
		got, err := b.read(ctx)
		if err != nil {
			return err
		}
		if got.ID != id {
			continue
		}
		if got.Error != nil {
			return fmt.Errorf("browserbase: %s: %s", method, got.Error.Message)
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(got.Result, result)
	}
}

// waitEvent waits for an event of a tab's session.
func (b *browser) waitEvent(ctx context.Context, sessionID, method string) error {
	key := eventKey(sessionID, method)
	b.deadline(ctx)
	for b.events[key] == 0 {
		if _, err := b.read(ctx); err != nil {
			return err
		}
	}
	b.events[key]--
	return nil
}

// read reads one message, keeping it if it is an event.
func (b *browser) read(ctx context.Context) (cdpMessage, error) {
	var got cdpMessage
	if err := b.conn.ReadJSON(&got); err != nil {
		return cdpMessage{}, b.failed(ctx, err)
	}
	if got.Method != "" && got.ID == 0 {
		b.events[eventKey(got.SessionID, got.Method)]++
	}
	return got, nil
}

// failed is a connection error as the caller should see it: its context's
// end when that is why the connection gave up.
func (b *browser) failed(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// errNavigation is the browser saying it could not open the address.
var errNavigation = errors.New("browserbase: the browser could not open the address")
