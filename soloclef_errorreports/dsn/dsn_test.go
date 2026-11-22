package dsn

import "testing"

func TestParseFindsTheEnvelopeEndpointAndKey(t *testing.T) {
	project, err := Parse("https://abc123@errors.example.test/14")
	if err != nil {
		t.Fatal(err)
	}
	if project.EnvelopeURL != "https://errors.example.test/api/14/envelope/" || project.PublicKey != "abc123" {
		t.Errorf("got %+v", project)
	}
}

func TestParseRefusesWithoutQuotingTheValue(t *testing.T) {
	for _, bad := range []string{"errors.example.test", "https://errors.example.test/14", "https://secretkey@errors.example.test/"} {
		if _, err := Parse(bad); err != ErrNotADSN {
			t.Errorf("Parse(%q) = %v", bad, err)
		}
	}
}
