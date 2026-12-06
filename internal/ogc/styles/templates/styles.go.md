{{- /*gotype: github.com/PDOK/gokoala/internal/engine.TemplateData*/ -}}
{{/* @formatter:off */}}
{{ if or .Params.HasTiles .Params.HasMaps -}}
# {{ .Config.Title }} {{ i18n "Styles" }}

{{ i18n "StylesText" }}

{{ $baseUrl := .Config.BaseURL -}}

## Available Styles

{{ if .Params.HasTiles -}}
{{ $projections := .Params.AllProjections -}}
{{ range $style := .Config.OgcAPI.Styles.SupportedStyles -}}
{{ if $style.HasFormat "mapbox" -}}
{{ range $srs := $.Params.SupportedProjections -}}
{{ $projection := get $projections (index $srs).Srs -}}
### {{ $style.Title }} ({{ $projection }})

- **Style:** [{{ $baseUrl }}/styles/{{ $style.ID }}__{{ lower $projection }}]({{ $baseUrl }}/styles/{{ $style.ID }}__{{ lower $projection }})
- **Format:** Mapbox style
- **Metadata:** [{{ i18n "StyleMetadata" }}]({{ $baseUrl }}/styles/{{ $style.ID }}__{{ lower $projection }}/metadata)

{{ end -}}
{{ end -}}
{{ if $style.HasFormat "sld10" -}}
### {{ $style.Title }}

- **Style:** [{{ $baseUrl }}/styles/{{ $style.ID }}?f=sld10]({{ $baseUrl }}/styles/{{ $style.ID }}?f=sld10)
- **Format:** SLD 1.0
- **Metadata:** [{{ i18n "StyleMetadata" }}]({{ $baseUrl }}/styles/{{ $style.ID }}/metadata)

{{ end -}}
{{ end -}}
{{ end -}}
{{ if .Params.HasMaps -}}
{{ if .Config.OgcAPI.Maps.Dataset -}}
{{ range $style := .Config.OgcAPI.Maps.Dataset.GetStyles -}}
### {{ $style.Title }}

- **Style:** {{ $style.ID }}
- **Map:** [PNG]({{ $baseUrl }}/styles/{{ $style.ID }}/map?f=png), [JPEG]({{ $baseUrl }}/styles/{{ $style.ID }}/map?f=jpeg), [HTML]({{ $baseUrl }}/styles/{{ $style.ID }}/map?f=html)
- **{{ i18n "Legend" }}:** [{{ i18n "Legend" }}]({{ $baseUrl }}/styles/{{ $style.ID }}/legend)

{{ end -}}
{{ end -}}
{{ range $coll := .Config.OgcAPI.Maps.Collections -}}
{{ range $style := $coll.GetStyles -}}
### {{ $style.Title }}

- **Style:** {{ $.Config.MapsStyleID $coll.ID $style.ID }}
- **Map:** [PNG]({{ $baseUrl }}/collections/{{ $coll.ID }}/styles/{{ $style.ID }}/map?f=png), [JPEG]({{ $baseUrl }}/collections/{{ $coll.ID }}/styles/{{ $style.ID }}/map?f=jpeg), [HTML]({{ $baseUrl }}/collections/{{ $coll.ID }}/styles/{{ $style.ID }}/map?f=html)
- **{{ i18n "Legend" }}:** [{{ i18n "Legend" }}]({{ $baseUrl }}/collections/{{ $coll.ID }}/styles/{{ $style.ID }}/legend)

{{ end -}}
{{ end -}}
{{ end -}}
{{- end }}

{{/* @formatter:on */}}