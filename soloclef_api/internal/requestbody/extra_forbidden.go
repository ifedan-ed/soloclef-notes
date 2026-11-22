package requestbody

// ExtraForbidden is the message for a key a body that refuses extras did not
// declare.
const ExtraForbidden = "Extra inputs are not permitted"

// RefuseExtras refuses every key the body's shape did not declare.
//
// Most bodies ignore an undeclared field, so it is a 200. A body calls this
// when it refuses them *for a reason a client can hit*: the account profile
// update (internal/accountprofile) deliberately does not take `email` or
// `password`, and the refusal is how a client that sends either learns it
// was not changed. Ignoring them would answer 200 to a request that changed
// no address.
//
// The order, for `{"display_name": 5, "nope": 1, "zz": 2}`:
//
//   - the **declared** fields' failures come first, in declaration order, and
//     the extras after them. So this is called after every declared field has
//     been read, not before.
//   - the extras are reported in the order the **request** wrote them, not
//     sorted, which is why it walks the decoded object's keys
//     (wirejson.Object keeps insertion order).
//
// Each extra is its own failure under its own name, so a body with two of them
// is answered with two.
func (m *Model) RefuseExtras(declared ...string) {
	for _, key := range m.body.Keys() {
		if !names(declared, key) {
			m.reject(ExtraForbidden, key)
		}
	}
}

func names(declared []string, key string) bool {
	for _, name := range declared {
		if name == key {
			return true
		}
	}
	return false
}
