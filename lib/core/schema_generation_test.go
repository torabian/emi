package core

import (
	"os"
	"strings"
	"testing"
)

// The committed schemas are what editors autocomplete from, so a feature (or any other
// definition) added without regenerating them would not be offered.
func TestCommittedSchemaIsCurrent(t *testing.T) {
	want := genModuleSpec()
	for _, path := range []string{"../../.vscode/emi-module-spec.json", "../../playground/public/emi-module-spec.json"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(string(got)) != strings.TrimSpace(want) {
			t.Errorf("%s is out of date: run `make spec`", path)
		}
	}
}

func TestSchemaOffersRegisteredFeatures(t *testing.T) {
	withTestFeature(t)
	spec := genModuleSpec()
	for _, name := range []string{"mark", "size", "tone"} {
		if !strings.Contains(spec, `"`+name+`"`) {
			t.Errorf("the schema does not offer %q", name)
		}
	}
}
