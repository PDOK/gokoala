package styles

import (
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/engine"
	"github.com/PDOK/gokoala/internal/engine/util"
	"github.com/go-chi/chi/v5"
)

const (
	templatesDir = "internal/ogc/styles/templates/"
	stylesPath   = "/styles"
)

var (
	defaultProjection = ""

	stylesBreadcrumbs = []engine.Breadcrumb{
		{
			Name: "Styles",
			Path: "styles",
		},
	}
)

type stylesTemplateData struct {
	// Projection used by default
	DefaultProjection string

	// All supported projections for this dataset
	SupportedProjections []config.SupportedSrs

	// All supported projections by GoKoala (for tiles)
	AllProjections map[string]any

	HasTiles bool

	HasMaps bool
}

type stylesMetadataTemplateData struct {
	// Metadata about this style
	Metadata config.Style

	// Projection used by this style
	Projection string

	CollectionID string
}

type styleTemplateData struct {
	config.Style
	CollectionID string
}

type Styles struct {
	engine *engine.Engine
}

func NewStyles(e *engine.Engine) *Styles {
	styles := &Styles{engine: e}

	// OGC API Styles (with OGC API Tiles) is optional, e.g. when only OGC API Maps is configured.
	hasTiles := e.Config.OgcAPI.Styles != nil && e.Config.OgcAPI.Tiles != nil
	data := &stylesTemplateData{
		HasTiles: hasTiles,
		HasMaps:  e.Config.OgcAPI.Maps != nil,
	}
	if hasTiles {
		setupTilesStyles(e, data)
	}

	hasDatasetMap := e.Config.OgcAPI.Styles != nil &&
		e.Config.OgcAPI.Maps != nil && e.Config.OgcAPI.Maps.Dataset != nil
	hasCollectionsMap := e.Config.OgcAPI.Styles != nil &&
		e.Config.OgcAPI.Maps != nil && len(e.Config.OgcAPI.Maps.Collections) > 0
	if hasTiles || hasDatasetMap {
		e.Router.Get(stylesPath+"/{style}", styles.Style())
		e.Router.Get(stylesPath+"/{style}/metadata", styles.Metadata())
		e.Router.Get(stylesPath+"/{style}/legend", styles.Legend())
		renderStylesWithoutProjection(e)
	}
	if hasCollectionsMap {
		e.Router.Get("/collections/{collectionId}/styles/{styleId}", styles.CollectionStyle())
		e.Router.Get("/collections/{collectionId}/styles/{styleId}/metadata", styles.CollectionMetadata())
		renderCollectionStyles(e)
	}

	e.RenderTemplatesWithParams(stylesPath,
		data,
		stylesBreadcrumbs,
		engine.NewTemplateKey(templatesDir+"styles.go.json"),
		engine.NewTemplateKey(templatesDir+"styles.go.html"),
		engine.NewTemplateKey(templatesDir+"styles.go.md"))

	e.Router.Get(stylesPath, styles.Styles())

	return styles
}

// separate function for setting up Tiles Styles, so Tiles and Maps do not get mixed up
func setupTilesStyles(e *engine.Engine, data *stylesTemplateData) {
	// default style must be the first entry in supported styles
	if e.Config.OgcAPI.Styles.Default != e.Config.OgcAPI.Styles.SupportedStyles[0].ID {
		log.Fatalf("default style must be first entry in supported styles. '%s' does not match '%s'",
			e.Config.OgcAPI.Styles.SupportedStyles[0].ID, e.Config.OgcAPI.Styles.Default)
	}

	supportedProjections := e.Config.OgcAPI.Tiles.GetProjections()
	if len(supportedProjections) == 0 {
		log.Fatalf("failed to setup OGC API Styles, no supported projections (SRS) found in OGC API Tiles")
	}
	defaultProjection = strings.ToLower(config.AllTileProjections[supportedProjections[0].Srs])

	data.DefaultProjection = defaultProjection
	data.SupportedProjections = supportedProjections
	data.AllProjections = util.Cast(config.AllTileProjections)

	renderStylesPerProjection(e, supportedProjections)
}

func (s *Styles) Styles() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := engine.NewTemplateKey(
			templatesDir+"styles.go."+s.engine.CN.NegotiateFormat(r), s.engine.WithNegotiatedLanguage(w, r))
		s.engine.Serve(w, r, engine.ServeTemplate(key))
	}
}

func (s *Styles) Style() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		styleParam := chi.URLParam(r, "style")
		format := s.engine.CN.NegotiateFormat(r)

		var instanceName, styleID string
		switch format {
		case engine.FormatHTML, engine.FormatMarkdown:
			instanceName, styleID = s.resolveStyle(styleParam, nil)
		default:
			// Use the requested format when it is a supported stylesheet format.
			// Otherwise, fall back to Mapbox or SLD.
			if !slices.Contains(s.engine.CN.GetSupportedStyleFormats(), format) {
				if s.hasMapboxStyle(styleParam) || !s.hasSLDStyle(styleParam) {
					format = engine.FormatMapboxStyle
				} else {
					format = engine.FormatSLD
				}
			}
			instanceName, styleID = s.resolveStyle(styleParam, &format)
		}

		s.serveStyle(w, r, styleID, instanceName, format)
	}
}

func (s *Styles) CollectionStyle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		collectionID := chi.URLParam(r, "collectionId")
		styleID := chi.URLParam(r, "styleId")
		if !s.engine.Config.OgcAPI.Maps.CollectionHasStyle(collectionID, styleID) {
			engine.RenderProblem(engine.ProblemNotFound, w)
			return
		}

		format := s.engine.CN.NegotiateFormat(r)
		switch format {
		case engine.FormatHTML, engine.FormatMarkdown:
		default:
			if !slices.Contains(s.engine.CN.GetSupportedStyleFormats(), format) {
				if s.hasSLDStyle(styleID) {
					format = engine.FormatSLD
				} else {
					format = engine.FormatMapboxStyle
				}
			}
		}

		instanceName := collectionID + "/" + styleID
		s.serveStyle(w, r, styleID, instanceName, format)
	}
}

func (s *Styles) serveStyle(w http.ResponseWriter, r *http.Request, styleID, instanceName, format string) {
	var key engine.TemplateKey
	switch format {
	case engine.FormatHTML, engine.FormatMarkdown:
		key = engine.NewTemplateKey(
			templatesDir+"style.go."+format,
			engine.WithInstanceName(instanceName),
			s.engine.WithNegotiatedLanguage(w, r))
	default:
		key = engine.TemplateKey{
			Name:         styleID + s.engine.CN.GetStyleFormatExtension(format),
			Directory:    s.engine.Config.OgcAPI.Styles.StylesDir,
			Format:       format,
			InstanceName: instanceName + "." + format,
			Language:     s.engine.CN.NegotiateLanguage(w, r),
		}
	}
	s.engine.Serve(w, r, engine.ServeTemplate(key))
}

func (s *Styles) Metadata() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		styleParam := chi.URLParam(r, "style")
		instanceName, _ := s.resolveStyle(styleParam, nil)
		s.serveMetadata(w, r, instanceName)
	}
}

func (s *Styles) CollectionMetadata() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		collectionID := chi.URLParam(r, "collectionId")
		styleID := chi.URLParam(r, "styleId")
		if !s.engine.Config.OgcAPI.Maps.CollectionHasStyle(collectionID, styleID) {
			engine.RenderProblem(engine.ProblemNotFound, w)
			return
		}

		s.serveMetadata(w, r, collectionID+"/"+styleID)
	}
}

func (s *Styles) serveMetadata(w http.ResponseWriter, r *http.Request, instanceName string) {
	key := engine.NewTemplateKey(
		templatesDir+"styleMetadata.go."+s.engine.CN.NegotiateFormat(r),
		engine.WithInstanceName(instanceName),
		s.engine.WithNegotiatedLanguage(w, r))
	s.engine.Serve(w, r, engine.ServeTemplate(key))
}

func (s *Styles) hasSLDStyle(id string) bool {
	return s.hasFormat(id, engine.FormatSLD)
}

func (s *Styles) hasMapboxStyle(id string) bool {
	return s.hasFormat(id, engine.FormatMapboxStyle)
}

func (s *Styles) hasFormat(id, format string) bool {
	return s.engine.Config.OgcAPI.Styles != nil &&
		slices.ContainsFunc(s.engine.Config.OgcAPI.Styles.SupportedStyles, func(style config.Style) bool {
			return style.ID == id && style.HasFormat(format)
		})
}

func (s *Styles) Legend() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		styleParam := chi.URLParam(r, "style")
		_, styleID := s.resolveStyle(styleParam, nil)

		maps := s.engine.Config.OgcAPI.Maps
		style := s.engine.Config.OgcAPI.Styles.GetStyle(styleID)
		if style == nil || !style.HasLegend() || maps.IsCollectionOnlyStyle(styleID) ||
			(s.engine.Config.OgcAPI.Tiles == nil && !maps.IsDatasetStyle(styleParam)) {
			engine.RenderProblem(engine.ProblemNotFound, w, "no legend configured for style "+styleID)
			return
		}
		s.engine.ServeResource(w, r, *style.Legend)
	}
}

// resolveStyle determines whether a style needs a projection suffix.
func (s *Styles) resolveStyle(styleParam string, styleFormat *string) (style, styleID string) {
	// SLD styles do not use separate styles per projection.
	switch {
	case styleFormat != nil && *styleFormat == engine.FormatSLD:
		return styleParam, styleParam
	case styleFormat == nil && s.hasSLDStyle(styleParam):
		return styleParam, styleParam
	}

	styleID = strings.Split(styleParam, config.StyleProjectionDelimiter)[0]

	// Previously, the API did not utilise separate styles per projection; whereas the current implementation
	// advertises Mapbox styles for each available projection.
	// To ensure that the use of style URLs without projection remains possible for previously published APIs,
	// Mapbox URLs without an explicit projection are defaulted to the first configured projection.
	style = styleParam
	if styleParam == styleID {
		style = styleParam + config.StyleProjectionDelimiter + defaultProjection
	}

	return style, styleID
}

func renderStylesPerProjection(e *engine.Engine, supportedProjections []config.SupportedSrs) {
	// Mapbox styles use Tile projections; other styles keep their original ID.
	for _, style := range e.Config.OgcAPI.Styles.SupportedStyles {
		if !style.HasFormat(engine.FormatMapboxStyle) {
			continue
		}
		for _, supportedSrs := range supportedProjections {
			projection := config.AllTileProjections[supportedSrs.Srs]
			styleInstanceID := style.ID + config.StyleProjectionDelimiter + strings.ToLower(projection)
			renderStyle(e, style, styleInstanceID, projection, supportedSrs.ZoomLevelRange, engine.FormatMapboxStyle, "")
		}
	}
}

func renderStylesWithoutProjection(e *engine.Engine) {
	for _, style := range e.Config.OgcAPI.Styles.SupportedStyles {
		maps := e.Config.OgcAPI.Maps
		// Collection-only styles are not advertised at the global level.
		if maps.IsCollectionOnlyStyle(style.ID) {
			continue
		}
		// Maps stylesheets are currently assumed to use SLD.
		if style.HasFormat(engine.FormatSLD) {
			renderStyle(e, style, style.ID, "", config.ZoomLevelRange{}, engine.FormatSLD, "")
		}
	}
}

func renderCollectionStyles(e *engine.Engine) {
	for _, collection := range e.Config.OgcAPI.Maps.Collections {
		for _, ref := range collection.GetStyles() {
			style := e.Config.OgcAPI.Styles.GetStyle(ref.ID)
			if style == nil {
				log.Fatalf("style %q for maps collection %q is not configured in ogcApi.styles", ref.ID, collection.ID)
			}
			if style.HasFormat(engine.FormatSLD) {
				renderStyle(e, *style, collection.ID+"/"+style.ID, "", config.ZoomLevelRange{}, engine.FormatSLD, collection.ID)
			}
		}
	}
}

func renderStyle(e *engine.Engine, style config.Style, styleInstanceID string,
	projection string, zoomLevelRange config.ZoomLevelRange, format, collectionID string) {
	style.Formats = []config.StyleFormat{{Format: format}}
	title := style.Title
	if projection != "" {
		title += " (" + projection + ")"
	}
	path, breadcrumbs := stylePathAndBreadcrumbs(style.ID, styleInstanceID, collectionID)
	styleBreadcrumb := engine.Breadcrumb{Name: title, Path: strings.TrimPrefix(path, "/")}
	data := &stylesMetadataTemplateData{Metadata: style, Projection: projection, CollectionID: collectionID}
	metadataPath := path + "/metadata"
	// Render template (metadata)
	e.RenderTemplatesWithParams(metadataPath, data, nil,
		engine.NewTemplateKey(templatesDir+"styleMetadata.go.json", engine.WithInstanceName(styleInstanceID)))
	metadataBreadcrumbs := append(append([]engine.Breadcrumb{}, breadcrumbs...), styleBreadcrumb,
		engine.Breadcrumb{Name: "Metadata", Path: strings.TrimPrefix(metadataPath, "/")})
	e.RenderTemplatesWithParams(metadataPath, data, metadataBreadcrumbs,
		engine.NewTemplateKey(templatesDir+"styleMetadata.go.html", engine.WithInstanceName(styleInstanceID)),
		engine.NewTemplateKey(templatesDir+"styleMetadata.go.md", engine.WithInstanceName(styleInstanceID)))

	formatExtension := e.CN.GetStyleFormatExtension(format)
	styleKey := engine.TemplateKey{
		Name:         style.ID + formatExtension,
		Directory:    e.Config.OgcAPI.Styles.StylesDir,
		Format:       format,
		InstanceName: styleInstanceID + "." + format,
	}
	// Render template (stylesheet)
	e.RenderTemplatesWithParams(path, struct {
		Projection     string
		ZoomLevelRange config.ZoomLevelRange
	}{Projection: projection, ZoomLevelRange: zoomLevelRange}, nil, styleKey)

	// Render template (HTML/Markdown)
	styleBreadCrumbs := append(append([]engine.Breadcrumb{}, breadcrumbs...), styleBreadcrumb)
	e.RenderTemplatesWithParams(path, &styleTemplateData{Style: style, CollectionID: collectionID}, styleBreadCrumbs,
		engine.NewTemplateKey(templatesDir+"style.go.html", engine.WithInstanceName(styleInstanceID)),
		engine.NewTemplateKey(templatesDir+"style.go.md", engine.WithInstanceName(styleInstanceID)))
}

func stylePathAndBreadcrumbs(styleID, instanceID, collectionID string) (string, []engine.Breadcrumb) {
	if collectionID == "" {
		return stylesPath + "/" + instanceID, stylesBreadcrumbs
	}

	return "/collections/" + collectionID + stylesPath + "/" + styleID, []engine.Breadcrumb{
		{Name: "Collections", Path: "collections"},
		{Name: collectionID, Path: "collections/" + collectionID},
		{Name: "Styles", Path: "collections/" + collectionID + stylesPath},
	}
}
