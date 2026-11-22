package searchconnectors

import (
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// This file is what of a connection's stored `config` a read shows.
//
// # Why there is a list at all
//
// The column is where every connection keeps its credential. A Drive grant's
// tokens and client secret and a Nextcloud app password are ciphertext
// there, under the server's key. Answered as stored, a ciphertext could be
// copied out of a response, written into another connection, and decrypted
// by the server there to act with the first connection's grant.
//
// So a read shows only the keys named here for the connection's type, for
// every caller, the owner included; and the generic writes refuse any key
// that is not one of them. It is a list of what is shown and
// not of what is hidden so that a credential field added later is hidden
// until someone decides otherwise.
//
// Nothing here decrypts or compares anything: it is a choice of keys.

// publicKeys is the shown keys per connector type. Every connector type the
// column's enum can hold has an entry, and a type without one is an error
// (the route's 500), never "show everything" and never "show nothing".
var publicKeys = map[string]map[string]bool{
	// The person's picks and the reconnect flag. Not the grant.
	"GOOGLE_DRIVE_CONNECTOR": {
		"selected_folders": true, "selected_files": true,
		"indexing_options": true, "auth_expired": true,
	},
	// Nothing: the row is a login.
	"NEXTCLOUD_CONNECTOR": {},
	// The mailboxes, which mailboxes.go then reduces.
	mailboxType: {"accounts": true},
	// The page list. Not the crawler key, which was stored in the clear.
	"WEBCRAWLER_CONNECTOR": {"INITIAL_URLS": true},
	// The server settings, shown with their secrets as masks
	// (server_public.go); who added it; the reconnect flag. Not the cached tool definitions, which are text a
	// remote server chose.
	serverTypeTag: {
		"server_config": true, "server_origin": true,
		"auth_expired": true,
	},
}

// publicConfig is the shown part of a config: the type's public keys in the
// order they are stored, then the one reduction the type has --
// the masked settings for an MCP server, the nine fields for a mailbox.
//
// A key is compared byte for byte, so one holding a lone surrogate
// (surrogates.go) is simply not one of the names and is left out.
func publicConfig(connection Connection, config *wirejson.Object) (*wirejson.Object, error) {
	connectionType := connection.Type
	allowed, known := publicKeys[connectionType]
	if !known {
		return nil, errRowRefused
	}
	shown := wirejson.NewObject()
	for _, key := range config.Keys() {
		if allowed[key] {
			value, _ := config.Get(key)
			shown.Set(key, value)
		}
	}
	switch connectionType {
	case serverTypeTag:
		return publicConnectorConfig(connection, shown)
	case mailboxType:
		return publicMailboxConfig(shown), nil
	}
	return shown, nil
}

// cannotBeStored is whether text holds U+0000 or a lone surrogate, neither of which a connection's config
// can give back once it is stored. The first makes every later statement
// that casts the column to jsonb fail; the second makes every read of the
// row, and of every list it is in, a 500.
//
// Of the two, only U+0000 can reach a route of the API in a request: a
// body carrying a lone surrogate is refused by internal/requestbody before
// any route runs. testdata/value_tables.json holds both.
func cannotBeStored(text string) bool {
	return strings.ContainsRune(text, 0) || hasLoneSurrogate(text)
}
