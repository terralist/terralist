package docs

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/template"

	"github.com/hashicorp/terraform-config-inspect/tfconfig"
)

// EnvDocsTemplatePath names the environment variable that, when set to a
// non-empty path, points at a Go text/template used to render module
// documentation instead of the built-in default. It is resolved at render time
// so that it can be changed without restarting the process.
const EnvDocsTemplatePath = "TERRALIST_DOCS_TEMPLATE_PATH"

// ModuleTemplateContext is the value exposed to the documentation template.
// Embedding *tfconfig.Module keeps the standard Terraform fields
// (Path, Variables, Outputs, ...) available, while Metadata carries the
// free-form key/value pairs decoded from METADATA.yml.
type ModuleTemplateContext struct {
	*tfconfig.Module
	Metadata map[string]string
}

// defaultModuleTemplate renders the documentation for a module. It is kept in
// sync with the template previously provided by terraform-config-inspect's
// RenderMarkdown so that behaviour is unchanged when no override is configured.
const defaultModuleTemplate = `
# Module {{ tt .Path }}

{{- if .RequiredCore}}

Core Version Constraints:
{{- range .RequiredCore }}
* {{ tt . }}
{{- end}}{{end}}

{{- if .RequiredProviders}}

Provider Requirements:
{{- range $name, $req := .RequiredProviders }}
* **{{ $name }}{{ if $req.Source }} ({{ $req.Source | tt }}){{ end }}:** {{ if $req.VersionConstraints }}{{ commas $req.VersionConstraints | tt }}{{ else }}(any version){{ end }}
{{- end}}{{end}}

{{- if .Variables}}

## Input Variables
{{- range .Variables }}
* {{ tt .Name }}{{ if .Required }} (required){{else}} (default {{ json .Default | tt }}){{end}}
{{- if .Description}}: {{ .Description }}{{ end }}
{{- end}}{{end}}

{{- if .Outputs}}

## Output Values
{{- range .Outputs }}
* {{ tt .Name }}{{ if .Description}}: {{ .Description }}{{ end }}
{{- end}}{{end}}

{{- if .ManagedResources}}

## Managed Resources
{{- range .ManagedResources }}
* {{ printf "%s.%s" .Type .Name | tt }} from {{ tt .Provider.Name }}
{{- end}}{{end}}

{{- if .DataResources}}

## Data Resources
{{- range .DataResources }}
* {{ printf "data.%s.%s" .Type .Name | tt }} from {{ tt .Provider.Name }}
{{- end}}{{end}}

{{- if .ModuleCalls}}

## Child Modules
{{- range .ModuleCalls }}
* {{ tt .Name }} from {{ tt .Source }}{{ if .Version }} ({{ tt .Version }}){{ end }}
{{- end}}{{end}}

{{- if .Diagnostics}}

## Problems
{{- range .Diagnostics }}

## {{ severity .Severity }}{{ .Summary }}{{ if .Pos }}

(at {{ tt .Pos.Filename }} line {{ .Pos.Line }}{{ end }})
{{ if .Detail }}
{{ .Detail }}
{{- end }}

{{- end}}{{end}}

`

// defaultFuncMap registers the helpers the templates rely on. These match the
// FuncMap produced by terraform-config-inspect's RenderMarkdown so that the
// default behaviour is preserved and custom templates can reuse the same
// helpers.
func defaultFuncMap() template.FuncMap {
	return template.FuncMap{
		"tt": func(s string) string {
			return "`" + s + "`"
		},
		"commas": func(s []string) string {
			return strings.Join(s, ", ")
		},
		"json": func(v interface{}) (string, error) {
			j, err := json.Marshal(v)
			return string(j), err
		},
		"severity": func(s tfconfig.DiagSeverity) string {
			switch s {
			case tfconfig.DiagError:
				return "Error: "
			case tfconfig.DiagWarning:
				return "Warning: "
			default:
				return ""
			}
		},
	}
}

// renderMarkdown renders module documentation to w. When templatePath is empty
// or unset, the built-in default template is used and an error is returned only
// on execution failure. Otherwise the template is loaded from templatePath and
// an error is returned if it cannot be read or parsed. The caller is
// responsible for surfacing or handling such errors (the default is to fall
// back to the built-in template).
func renderMarkdown(w io.Writer, module *tfconfig.Module, metadata map[string]string, templatePath string) error {
	if strings.TrimSpace(templatePath) == "" {
		return renderMarkdownWithTemplate(w, module, metadata, defaultModuleTemplate)
	}

	src, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("could not read docs template %q: %w", templatePath, err)
	}

	tmpl, err := template.New("md").Funcs(defaultFuncMap()).Parse(string(src))
	if err != nil {
		return fmt.Errorf("could not parse docs template %q: %w", templatePath, err)
	}

	return tmpl.Execute(w, ModuleTemplateContext{Module: module, Metadata: metadata})
}

// renderMarkdownDefault renders module documentation to w using the built-in
// default template. It is the fallback path when an override template fails.
func renderMarkdownDefault(w io.Writer, module *tfconfig.Module, metadata map[string]string) error {
	return renderMarkdownWithTemplate(w, module, metadata, defaultModuleTemplate)
}

// renderMarkdownWithTemplate renders module documentation to w using the
// supplied template string. It is the single execution path used by both the
// built-in default and any override resolved from disk.
func renderMarkdownWithTemplate(w io.Writer, module *tfconfig.Module, metadata map[string]string, templateText string) error {
	tmpl, err := template.New("md").Funcs(defaultFuncMap()).Parse(templateText)
	if err != nil {
		return fmt.Errorf("could not parse docs template: %w", err)
	}

	return tmpl.Execute(w, ModuleTemplateContext{Module: module, Metadata: metadata})
}
