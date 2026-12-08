{{- /*gotype: github.com/PDOK/gokoala/internal/engine.TemplateData*/ -}}
{{/* @formatter:off */}}

{{ if .Params -}}
{{ $baseUrl := .Config.BaseURL -}}
{{ $stylePath := printf "/styles/%s" .Params.ID -}}
{{ if .Params.CollectionID }}{{ $stylePath = printf "/collections/%s/styles/%s" .Params.CollectionID .Params.ID }}{{ end -}}
# {{ .Config.Title }} {{ .Params.Title }}

{{ .Params.Description }}

{{ range .Params.Formats -}}
**Style URL:** [{{ $baseUrl }}{{ $stylePath }}?f={{ .Format }}]({{ $baseUrl }}{{ $stylePath }}?f={{ .Format }})
{{- end }}
{{- end }}

{{/* @formatter:on */}}