package api

import (
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCodesMatchSpec(t *testing.T) {
	t.Parallel()

	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `yaml:"enum"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}

	if err := yaml.Unmarshal(openapiSpec, &spec); err != nil {
		t.Fatal(err)
	}

	codes := incidentCodes()

	for schema, list := range map[string][]IncidentCode{"IncidentType": codes.Types, "Disposition": codes.Dispositions} {
		var want []string
		for _, c := range list {
			want = append(want, c.Code)
		}

		if got := spec.Components.Schemas[schema].Enum; !slices.Equal(got, want) {
			t.Errorf("the %s enum of the spec = %v, want %v", schema, got, want)
		}
	}
}
