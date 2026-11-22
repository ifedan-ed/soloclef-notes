package accountprofile

import (
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
)

// ReadChanges validates the profile update's body.
//
// Two declared fields, both optional text or null with no length constraint
// — the columns are unconstrained `varchar` — and every undeclared key
// refused. That refusal is the point: the body declares neither `email` nor
// `password` deliberately, so a client that sends either is told 422 rather
// than quietly having nothing changed. The same holds for `id`,
// `is_superuser`, `is_active` and `is_verified`.
//
// The failures are reported with the **declared** fields first in
// declaration order, then every extra in the order the request wrote them
// (internal/requestbody.RefuseExtras). So `{"nope": 1, "display_name": 5}`
// names display_name first.
func ReadChanges(contentType string, body []byte) (Changes, []errorenvelope.Failure, error) {
	object, failure, err := requestbody.Decode(contentType, body)
	if err != nil {
		return Changes{}, nil, err
	}
	if failure != nil {
		return Changes{}, []errorenvelope.Failure{*failure}, nil
	}

	model := requestbody.NewModel(object)
	changes := Changes{
		DisplayName: model.MaybeText("display_name", 0, 0),
		AvatarURL:   model.MaybeText("avatar_url", 0, 0),
	}
	model.RefuseExtras(updatableFields...)
	if !model.Valid() {
		return Changes{}, model.Failures(), nil
	}
	return changes, nil, nil
}
