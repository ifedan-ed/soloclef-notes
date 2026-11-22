package searchconnectors

import (
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// This file is the one shape a mailbox takes on its way out of the API.
//
// A stored account carries its password or its Microsoft token as
// ciphertext. Neither is returned, to anyone, the owner included: a
// ciphertext copied out of a response could be written into another
// connection, and the server would decrypt it there. So this is a choice of
// nine keys and involves no cipher.

// publicMailboxConfig is the config with
// `accounts`, when it has that key, replaced by the public view of each
// entry that is an object. validated() has already established that the key
// is absent, null, or a list of objects -- and null comes back as an empty
// list.
func publicMailboxConfig(config *wirejson.Object) *wirejson.Object {
	shown := wirejson.NewObject()
	for _, key := range config.Keys() {
		value, _ := config.Get(key)
		shown.Set(key, value)
	}
	if _, present := config.Get("accounts"); !present {
		return shown
	}
	public := []any{}
	if accounts, isList := config.GetOrNil("accounts").([]any); isList {
		for _, entry := range accounts {
			if account, isAccount := entry.(*wirejson.Object); isAccount {
				public = append(public, publicAccount(account))
			}
		}
	}
	shown.Set("accounts", public)
	return shown
}

// publicAccount is one account's nine keys, in this order -- a missing one
// is null, except the three with a rule of their own.
func publicAccount(account *wirejson.Object) *wirejson.Object {
	shown := wirejson.NewObject()
	shown.Set("id", account.GetOrNil("id"))
	shown.Set("label", account.GetOrNil("label"))
	shown.Set("host", account.GetOrNil("host"))
	shown.Set("port", account.GetOrNil("port"))
	// True when the key is missing, and whatever is stored -- a null
	// included -- when it is there.
	if useTLS, present := account.Get("use_tls"); present {
		shown.Set("use_tls", useTLS)
	} else {
		shown.Set("use_tls", true)
	}
	shown.Set("username", account.GetOrNil("username"))
	shown.Set("created_at", account.GetOrNil("created_at"))
	// The stored value when it is set (truthy), of whatever type it is;
	// "password" otherwise.
	if auth := account.GetOrNil("auth"); truthy(auth) {
		shown.Set("auth", auth)
	} else {
		shown.Set("auth", "password")
	}
	shown.Set("needs_reconnect", truthy(account.GetOrNil("needs_reconnect")))
	return shown
}
