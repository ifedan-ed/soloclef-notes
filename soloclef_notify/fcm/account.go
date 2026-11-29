package fcm

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"time"
)

// Account is a Firebase service account, from the JSON key file the
// Firebase console hands out (Project settings, Service accounts, Generate
// new private key). Three of its fields are used: the project the pushes are
// sent in, the account's address (the assertion's issuer), and its RSA key
// (which signs the assertion). The file's token_uri is not read: Google has
// one token service (TokenURL), and an address taken from a file would be
// a second, quiet place to point the key somewhere else.
type Account struct {
	ProjectID   string
	ClientEmail string
	key         *rsa.PrivateKey
}

// ParseAccount reads a service account's JSON key file. Every refusal names
// the field that is wrong and never a value, so the message can go to a log:
// the file holds a private key.
func ParseAccount(raw []byte) (*Account, error) {
	var file struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, errors.New("fcm: the service account file is not JSON (it is the key file the Firebase console downloads)")
	}
	switch {
	case file.Type != "service_account":
		return nil, errors.New(`fcm: the file is not a service account's key ("type": "service_account")`)
	case file.ProjectID == "":
		return nil, errors.New("fcm: the service account file has no project_id")
	case file.ClientEmail == "":
		return nil, errors.New("fcm: the service account file has no client_email")
	case file.PrivateKey == "":
		return nil, errors.New("fcm: the service account file has no private_key")
	}
	block, _ := pem.Decode([]byte(file.PrivateKey))
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New(`fcm: the service account's private_key is not a PEM "PRIVATE KEY"`)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("fcm: the service account's private_key is not a PKCS #8 key")
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("fcm: the service account's private_key is not an RSA key (a Google service account's always is)")
	}
	return &Account{ProjectID: file.ProjectID, ClientEmail: file.ClientEmail, key: key}, nil
}

// NewAccount is an account from its parts, for tests that sign with a key
// of their own.
func NewAccount(projectID, clientEmail string, key *rsa.PrivateKey) *Account {
	return &Account{ProjectID: projectID, ClientEmail: clientEmail, key: key}
}

// assertion is the signed JWT (RS256) that Google's token service trades
// for an access token: Google's "server to server" OAuth 2.0 flow (RFC
// 7523). It asks for the one scope sending needs, for an hour, the longest
// Google grants. Signed here with the standard library: a JWT library would
// be a dependency for twenty lines.
func (a *Account) assertion(audience string, now time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": a.ClientEmail, "scope": Scope, "aud": audience,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
