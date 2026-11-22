// Package jmapconnect connects an account's mailboxes on a JMAP server with
// an app password, and lists, tests and removes them.
//
//	GET    /api/v1/connectors/jmap/accounts                    the caller's JMAP mailboxes
//	POST   /api/v1/connectors/jmap/accounts                    connect one with an app password
//	DELETE /api/v1/connectors/jmap/accounts/{account_id}       remove one
//	POST   /api/v1/connectors/jmap/accounts/{account_id}/test  does it still sign in, may it send?
//
// # Why app passwords only
//
// Every JMAP server can issue an app password, and connecting with one
// needs nothing registered with the server. The server's session is found
// at /.well-known/jmap on the address the person typed, and the password is
// sent there only (soloclef_assistant/jmapaccounts.Mail.ConnectAppPassword).
//
// # Where this process connects
//
// A server's address is typed by a person, so every request to it goes
// through jmapaccounts.PublicNetwork: https on 443, that host only, public
// addresses only, checked at every connection, no redirects off it.
//
// # What is never returned
//
// No answer holds a password or its ciphertext: a mailbox is always shown
// as the fields of shownAccount.
package jmapconnect

// The paths.
const (
	AccountsPath    = "/api/v1/connectors/jmap/accounts"
	AccountPath     = "/api/v1/connectors/jmap/accounts/{account_id}"
	AccountTestPath = "/api/v1/connectors/jmap/accounts/{account_id}/test"
)

// ServedRoutes is every route of this package as "METHOD path".
func ServedRoutes() []string {
	return []string{"GET " + AccountsPath, "POST " + AccountsPath, "DELETE " + AccountPath, "POST " + AccountTestPath}
}

// BodyRoutes is the one route that reads a small JSON body.
func BodyRoutes() []string { return []string{"POST " + AccountsPath} }

// What the routes say.
const (
	sessionRequired = "This action requires an interactive session"
	accountAbsent   = "Account not found"
	addressInvalid  = "The server's address must be an https address, such as https://mail.example.org"
)
