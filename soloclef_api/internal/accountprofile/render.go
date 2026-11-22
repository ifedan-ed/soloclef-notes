package accountprofile

import "git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"

// Build renders one account's profile, in the key order clients have always
// been sent: id, email, is_active, is_superuser, is_verified, display_name,
// avatar_url.
//
// `id` is the uuid's canonical text, the column's own text form.
func Build(profile Profile) *wirejson.Object {
	rendered := wirejson.NewObject()
	rendered.Set("id", profile.ID)
	rendered.Set("email", profile.Email)
	rendered.Set("is_active", profile.Active)
	rendered.Set("is_superuser", profile.Superuser)
	rendered.Set("is_verified", profile.Verified)
	rendered.Set("display_name", textOrNil(profile.DisplayName))
	rendered.Set("avatar_url", textOrNil(profile.AvatarURL))
	return rendered
}

func textOrNil(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
