# Readme configuration

A README is generated for each module based on the terraform objects.

You can customize and extend the README with a Go template.

**If the template contains syntax issues**, Terralist will fallback to the default template.

To configura a custom template, use the environment variable `TERRALIST_DOCS_TEMPLATE_PATH`.

The value should point to a valid Go template, eg. "/home/terralist/readme.tpl".

## Enriching the template

You can create placeholders by adding the file `METADATA.yml` to the Terraform module directory.

For example: if you want to include a link to your module sourcecode you can do that like this:

```yaml
# METADATA.yml
git: https//github.com/example/
```

```golang
# readme.tpl

github soure: {{ .Metadata.git }}
```

## Default Template

You may use the default template below as a basis for your own.

```golang
# {{ tt .Path }}

{{- if .RequiredCore }}

Core Version Constraints:
{{- range .RequiredCore }}
* {{ tt . }}
{{- end }}{{ end }}

{{- if .RequiredProviders }}

Provider Requirements:
{{- range $name, $req := .RequiredProviders }}
* **{{ $name }}{{ if $req.Source }} ({{ $req.Source | tt }}){{ end }}:** {{ if $req.VersionConstraints }}{{ commas $req.VersionConstraints | tt }}{{ else }}(any version){{ end }}
{{- end }}{{ end }}

{{- if .Variables }}

Input Variables:
{{- range .Variables }}
* {{ tt .Name }}{{ if .Required }} (required){{else}} (default {{ json .Default | tt }}){{end}}
{{- if .Description }}: {{ .Description }}{{ end }}
{{- end }}{{ end }}

{{- if .Outputs }}

Output Values:
{{- range .Outputs }}
* {{ tt .Name }}{{ if .Description }}: {{ .Description }}{{ end }}
{{- end }}{{ end }}

{{- if .ManagedResources }}

Managed Resources:
{{- range .ManagedResources }}
* {{ printf "%s.%s" .Type .Name | tt }} from {{ tt .Provider.Name }}
{{- end }}{{ end }}

{{- if .DataResources }}

Data Resources:
{{- range .DataResources }}
* {{ printf "data.%s.%s" .Type .Name | tt }} from {{ tt .Provider.Name }}
{{- end }}{{ end }}

{{- if .Diagnostics }}

## Problems
{{- range .Diagnostics }}

## {{ severity .Severity }}{{ .Summary }}{{ if .Pos }}

(at {{ tt .Pos.Filename }} line {{ .Pos.Line }}{{ end }})
{{ if .Detail }}
{{ .Detail }}
{{- end }}
{{- end }}{{ end }}
```
