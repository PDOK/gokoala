{{- /*gotype: github.com/PDOK/gokoala/internal/engine.TemplateData*/ -}}
{{/* @formatter:off */}}
{{ if .Params -}}

{{ $baseUrl := .Config.BaseURL -}}
{{ $style := .Params.Metadata.ID -}}
{{ $projection := .Params.Projection -}}
{{ $collectionOnlyStyle := false -}}
{{ if .Config.OgcAPI.Maps }}{{ $collectionOnlyStyle = .Config.OgcAPI.Maps.IsCollectionOnlyStyle $style }}{{ end -}}
{{ $externalStyleId := $style -}}
{{ if $projection }}{{ $externalStyleId = printf "%s__%s" $style (lower $projection) }}{{ end -}}
{{ $stylePath := printf "/styles/%s" $externalStyleId -}}
{{ if .Params.CollectionID }}{{ $stylePath = printf "/collections/%s/styles/%s" .Params.CollectionID $style }}{{ end -}}
# {{ .Config.Title }} {{ .Params.Metadata.Title }} Metadata

{{ .Params.Metadata.Description }}

{{ if .Params.Metadata.Keywords -}}
**{{ i18n "Keywords" }}:** {{ .Params.Metadata.Keywords | join ", " }}
{{- end }}
{{ if .Params.Metadata.LastUpdated -}}
**{{ i18n "LastUpdated" }}:** {{ default "-" (toDate "2006-01-02T15:04:05Z07:00" .Params.Metadata.LastUpdated | date "2006-01-02") }}
{{- end }}
{{ if .Params.Metadata.Version -}}
**{{ i18n "Version" }}:** {{ default "-" .Params.Metadata.Version }}
{{- end }}
**{{ i18n "License" }}:** [{{ .Config.License.Name }}]({{ .Config.License.URL }})
{{ if .Config.Support -}}
**{{ i18n "Support" }}:** [{{ .Config.Support.Name }}]({{ .Config.Support.URL }})
{{- end }}

{{ range $sh_index, $styleFormat := .Params.Metadata.Formats -}}
    {{ if eq $styleFormat.Format "mapbox" -}}
**Styling:** [{{ i18n "View" }} Mapbox Style]({{ $baseUrl }}/styles/{{ $style }}__{{ lower $projection }}?f=mapbox)
    {{ else if eq $styleFormat.Format "sld10" -}}
**Styling:** [{{ i18n "View" }} SLD 1.0 Style]({{ $baseUrl }}{{ $stylePath }}?f=sld10)
    {{ end -}}
{{- end }}
    
{{ if and .Params.Metadata.Legend .Config.Resources (or .Params.CollectionID (not $collectionOnlyStyle)) -}}
## {{ i18n "Legend" }}

![{{ .Params.Metadata.Legend }} {{ i18n "Legend" }}]({{ $baseUrl }}{{ $stylePath }}/legend)
{{- end }}

{{- end }}
{{/* @formatter:on */}}