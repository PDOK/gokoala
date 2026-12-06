{{- /*gotype: github.com/PDOK/gokoala/internal/engine.TemplateData*/ -}}
{{/* @formatter:off */}}

{{ if .Params -}}
{{ $baseUrl := .Config.BaseURL -}}
# {{ .Config.Title }} {{ .Params.Title }}

{{ .Params.Description }}

{{ range .Params.Formats -}}
**Style URL:** [{{ $baseUrl }}/styles/{{ $.Params.ID }}?f={{ .Format }}]({{ $baseUrl }}/styles/{{ $.Params.ID }}?f={{ .Format }})
{{- end }}
{{- end }}

{{/* @formatter:on */}}