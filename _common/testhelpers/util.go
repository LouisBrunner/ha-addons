package testhelpers

import (
	"strings"
	"testing"
	"text/template"

	"go.yaml.in/yaml/v3"
)

func merge(dst, src map[string]any) {
	for k, v := range src {
		sm, sok := v.(map[string]any)
		dm, dok := dst[k].(map[string]any)
		switch {
		case sok && dok:
			merge(dm, sm)
		case sok:
			nm := map[string]any{}
			merge(nm, sm)
			dst[k] = nm
		default:
			dst[k] = v
		}
	}
}

// Render executes text as a text/template with the given data.
func Render(t *testing.T, text string, data any) string {
	t.Helper()
	var out strings.Builder
	err := template.Must(template.New("options").Parse(text)).Execute(&out, data)
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// Parse decodes a YAML or JSON document into generic maps.
func Parse(t *testing.T, text string) map[string]any {
	t.Helper()
	var doc map[string]any
	err := yaml.Unmarshal([]byte(text), &doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
