{{- /*gotype: github.com/PDOK/gokoala/internal/engine.TemplateData*/ -}}
{{/* @formatter:off */}}
{{ if or .Params.HasTiles .Params.HasMaps -}}
# {{ .Config.Title }} {{ i18n "Styles" }}

{{ i18n "StylesText" }}

{{ $baseUrl := .Config.BaseURL -}}

## Available Styles

{{ if .Config.OgcAPI.Styles -}}
{{ $projections := .Params.AllProjections -}}
{{ range $style := .Config.OgcAPI.Styles.SupportedStyles -}}
{{ $datasetStyle := false -}}
{{ $collectionStyle := false -}}
{{ if $.Params.HasMaps }}{{ $datasetStyle = $.Config.OgcAPI.Maps.IsDatasetStyle $style.ID }}{{ end -}}
{{ if $.Params.HasMaps }}{{ $collectionStyle = $.Config.OgcAPI.Maps.IsCollectionStyle $style.ID }}{{ end -}}
{{ if and $.Params.HasTiles ($style.HasFormat "mapbox") -}}
{{ range $srs := $.Params.SupportedProjections -}}
{{ $projection := get $projections (index $srs).Srs -}}
### {{ $style.Title }} ({{ $projection }})

- **Style:** [{{ $baseUrl }}/styles/{{ $style.ID }}__{{ lower $projection }}]({{ $baseUrl }}/styles/{{ $style.ID }}__{{ lower $projection }})
- **Format:** Mapbox style
- **Metadata:** [{{ i18n "StyleMetadata" }}]({{ $baseUrl }}/styles/{{ $style.ID }}__{{ lower $projection }}/metadata)

{{ end -}}
{{ end -}}
{{ if $datasetStyle -}}
### {{ $style.Title }}

- **Style:** {{ $style.ID }}
- **Map:** [PNG]({{ $baseUrl }}/styles/{{ $style.ID }}/map?f=png), [JPEG]({{ $baseUrl }}/styles/{{ $style.ID }}/map?f=jpeg), [HTML]({{ $baseUrl }}/styles/{{ $style.ID }}/map?f=html)
{{ if $style.Legend -}}
- **{{ i18n "Legend" }}:** [{{ i18n "Legend" }}]({{ $baseUrl }}/styles/{{ $style.ID }}/legend)
{{ end }}
{{ else if and $.Params.HasTiles (not $collectionStyle) ($style.HasFormat "sld10") -}}
### {{ $style.Title }}

- **Style:** [{{ $baseUrl }}/styles/{{ $style.ID }}?f=sld10]({{ $baseUrl }}/styles/{{ $style.ID }}?f=sld10)
- **Format:** SLD 1.0
- **Metadata:** [{{ i18n "StyleMetadata" }}]({{ $baseUrl }}/styles/{{ $style.ID }}/metadata)

{{ end -}}
{{ end -}}
{{ end -}}
{{- end }}

{{/* @formatter:on */}}