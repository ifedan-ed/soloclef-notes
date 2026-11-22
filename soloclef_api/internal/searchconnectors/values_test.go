package searchconnectors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/testpostgres"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// valueTables is testdata/value_tables.json: the expected answers for the
// rules this package reads a stored config by. The tables were written
// independently of the Go code, so they test it rather than echo it.
type valueTables struct {
	Values []struct {
		JSON   string `json:"json"`
		Truthy bool   `json:"truthy"`
	} `json:"values"`
	Integers []struct {
		JSON   string `json:"json"`
		Raises bool   `json:"raises"`
	} `json:"integers"`
	// PublicKeys is which keys of one crowded config a read shows, per
	// connector type.
	PublicKeys []struct {
		ConnectorType string   `json:"connector_type"`
		Config        string   `json:"config"`
		Shown         []string `json:"shown"`
	} `json:"public_keys"`
	// Storable is cannotBeStored of a string given as JSON text.
	Storable []struct {
		JSON           string `json:"json"`
		CannotBeStored bool   `json:"cannot_be_stored"`
	} `json:"storable"`
}

func readValueTables(t *testing.T) valueTables {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "value_tables.json"))
	if err != nil {
		t.Fatalf("reading the value tables: %v", err)
	}
	var table valueTables
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatalf("parsing the value tables: %v", err)
	}
	if len(table.Values) == 0 || len(table.Integers) == 0 || len(table.PublicKeys) == 0 || len(table.Storable) == 0 {
		t.Fatal("one of the tables is empty, so it proves nothing")
	}
	return table
}

// TestValuesAreTruthyByTheRule replays the truth of every JSON value in the
// table, read the way a column is read.
func TestValuesAreTruthyByTheRule(t *testing.T) {
	table := readValueTables(t)
	for _, row := range table.Values {
		read, err := readColumn([]byte(row.JSON))
		if err != nil {
			t.Errorf("%s: %v", row.JSON, err)
			continue
		}
		if got := truthy(read); got != row.Truthy {
			t.Errorf("truthy(%s) = %v, want %v", row.JSON, got, row.Truthy)
		}
	}
	t.Logf("replayed %d values", len(table.Values))
}

// TestIntegersTooLongFailTheRead replays the refusal of a stored integer of
// more than maxIntegerDigits digits.
func TestIntegersTooLongFailTheRead(t *testing.T) {
	table := readValueTables(t)
	raising := 0
	for _, row := range table.Integers {
		_, err := readColumn([]byte(row.JSON))
		if (err != nil) != row.Raises {
			t.Errorf("a %d-character document: want refused=%v, the API answered %v",
				len(row.JSON), row.Raises, err)
		}
		if row.Raises {
			raising++
		}
	}
	if raising == 0 || raising == len(table.Integers) {
		t.Errorf("%d of %d documents raise; the table cannot tell a constant from the rule",
			raising, len(table.Integers))
	}
}

// retiredKeys are keys the table shows that no longer exist: an MCP server's
// trusted_tools went with migration 00015, when every tool came to run
// without asking unless the person marks it (internal/agentrules).
var retiredKeys = map[string]map[string]bool{serverTypeTag: {"trusted_tools": true}}

// TestAReadShowsTheTablesKeys holds publicKeys to the table: for every
// connector type, which keys of one crowded config a read shows, in which
// order.
//
// The types are compared as sets first. A type the table has and the list
// does not, or the other way round, is a list that has drifted, and both
// fail.
func TestAReadShowsTheTablesKeys(t *testing.T) {
	table := readValueTables(t)
	recorded := map[string]bool{}
	hidden := 0
	for _, row := range table.PublicKeys {
		recorded[row.ConnectorType] = true
		if _, known := publicKeys[row.ConnectorType]; !known {
			t.Errorf("the table has a connector type %q the API's list does not", row.ConnectorType)
			continue
		}
		read, err := readColumn([]byte(row.Config))
		if err != nil {
			t.Fatalf("%s: the table's config cannot be read: %v", row.ConnectorType, err)
		}
		config, isObject := read.(*wirejson.Object)
		if !isObject {
			t.Fatalf("%s: the table's config is not an object", row.ConnectorType)
		}
		if row.ConnectorType == serverTypeTag {
			// A server's settings are stored sealed (00012), which the
			// table's config predates; the keys are what is compared.
			config.Set("server_config", sealedServerColumn(t, testpostgres.Alice, "https://mcp.example.com/mcp"))
		}
		shown, err := publicConfig(Connection{Type: row.ConnectorType, Config: config}, config)
		if err != nil {
			t.Errorf("%s: %v", row.ConnectorType, err)
			continue
		}
		// The table's answer, less the keys the API stopped showing on
		// purpose.
		want := []string{}
		for _, key := range row.Shown {
			if !retiredKeys[row.ConnectorType][key] {
				want = append(want, key)
			}
		}
		if got := append([]string{}, shown.Keys()...); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got  %q\n want %q", row.ConnectorType, got, want)
		}
		hidden += len(config.Keys()) - len(row.Shown)
	}
	for connectionType := range publicKeys {
		if !recorded[connectionType] {
			t.Errorf("the API's list has a connector type %q the table does not", connectionType)
		}
	}
	// A config of nothing but shown keys would pass a list that shows all.
	if hidden < 100 {
		t.Errorf("only %d keys were left out across all types; the table has lost its teeth", hidden)
	}
	if _, err := publicConfig(Connection{Type: "NO_SUCH_CONNECTOR"}, wirejson.NewObject()); err == nil {
		t.Error("a connector type with no entry was shown something; it must be refused")
	}
	t.Logf("replayed %d connector types; %d keys left out", len(table.PublicKeys), hidden)
}

// TestTextThatCannotBeStored replays cannotBeStored: U+0000 and the
// surrogates, at each edge of both.
func TestTextThatCannotBeStored(t *testing.T) {
	table := readValueTables(t)
	refused := 0
	for _, row := range table.Storable {
		read, err := readColumn([]byte(row.JSON))
		if err != nil {
			t.Errorf("%s: %v", row.JSON, err)
			continue
		}
		text, isText := read.(string)
		if !isText {
			t.Fatalf("%s: not a string", row.JSON)
		}
		if got := cannotBeStored(text); got != row.CannotBeStored {
			t.Errorf("cannotBeStored(%s) = %v, want %v", row.JSON, got, row.CannotBeStored)
		}
		if row.CannotBeStored {
			refused++
		}
	}
	if refused < 20 || refused > len(table.Storable)-20 {
		t.Errorf("%d of %d texts are refused; the table has lost its teeth", refused, len(table.Storable))
	}
	t.Logf("replayed %d texts, %d of them refused", len(table.Storable), refused)
}
