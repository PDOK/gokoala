package maps

import (
	"log"
	"net/http"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/engine"
	"github.com/PDOK/gokoala/internal/engine/util"
	"github.com/PDOK/gokoala/internal/ogc/features"
	"github.com/PDOK/gokoala/internal/ogc/features/domain"
	"github.com/PDOK/gokoala/internal/ogc/features/proj"
)

const (
	collectionsCrumb = "collections/"
)

var (
	mapsHTMLKey = engine.NewTemplateKey(templatesDir + "maps.go.html")
	mapsMDKey   = engine.NewTemplateKey(templatesDir + "maps.go.md")

	mapsByFormat = map[string]engine.TemplateKey{
		engine.FormatHTML:     mapsHTMLKey,
		engine.FormatMarkdown: mapsMDKey,
	}

	collectionsBreadcrumb = []engine.Breadcrumb{
		{
			Name: "Collections",
			Path: "collections",
		},
	}
)

type htmlMaps struct {
	engine   *engine.Engine
	projJSON string
}

type styleOption struct {
	ID    string
	Title string
}

type mapsPage struct {
	Dataset      bool
	CollectionID string
	StyleID      string
	Title        string

	CRS         string
	Bbox        string
	Transparent bool
	MMPerPixel  float64

	MinMMPerPixel float64
	MaxMMPerPixel float64

	Styles []styleOption

	SupportedSrs []config.MapsSupportedSrs
	ProjJSON     string
}

// newHTMLMaps render the requested as HTML or Markdown
func newHTMLMaps(e *engine.Engine) *htmlMaps {
	e.ParseTemplate(mapsHTMLKey)

	e.ParseTemplate(mapsMDKey)

	return &htmlMaps{
		engine:   e,
		projJSON: features.ConvertProjJSONBySRIDtoString(getProjJSONBySRID(e.Config.OgcAPI.Maps)),
	}
}

func (hm *htmlMaps) maps(w http.ResponseWriter, r *http.Request, format string, source config.MapSource, request MapRequest) {
	pageContent := &mapsPage{
		StyleID:      request.style,
		CRS:          string(request.resolved.crs),
		Bbox:         util.BboxToString(request.resolved.bbox),
		Transparent:  request.transparent,
		MMPerPixel:   request.resolved.mmPerPixel,
		Styles:       hm.styleOptions(source.GetStyles()),
		SupportedSrs: source.GetSupportedSrs(),
		ProjJSON:     hm.projJSON,
	}
	if limits, err := hm.engine.Config.OgcAPI.Maps.Limits.ParameterLimits(); err == nil {
		pageContent.MinMMPerPixel = limits.MinMMPerPixel
		pageContent.MaxMMPerPixel = limits.MaxMMPerPixel
	}

	var breadcrumbs []engine.Breadcrumb
	if collection, ok := source.(config.MapsCollection); ok {
		pageContent.CollectionID = collection.GetID()
		pageContent.Title = getCollectionTitle(collection.GetID(), collection.GetMetadata())
		breadcrumbs = getCollectionBreadcrumbs(collection.GetID(), pageContent.Title)
	} else {
		pageContent.Dataset = true
		pageContent.Title = hm.engine.Config.Title
		breadcrumbs = []engine.Breadcrumb{{Name: "Maps", Path: "map"}}
	}

	hm.engine.RenderAndServe(w, r,
		engine.ExpandTemplateKey(mapsByFormat[format], hm.engine.CN.NegotiateLanguage(w, r)),
		pageContent, breadcrumbs, nil)
}

func getProjJSONBySRID(maps *config.OgcAPIMaps) map[int]string {
	var supportedSrs []config.MapsSupportedSrs
	if maps.Dataset != nil {
		supportedSrs = append(supportedSrs, maps.Dataset.SupportedSrs...)
	}
	for _, collection := range maps.Collections {
		supportedSrs = append(supportedSrs, collection.SupportedSrs...)
	}

	result := make(map[int]string)
	for _, supported := range supportedSrs {
		srid, err := domain.EpsgToSrid(supported.Srs)
		if err != nil {
			log.Printf("Warning: invalid supported map CRS %q: %v", supported.Srs, err)
			continue
		}
		if _, exists := result[int(srid)]; exists {
			continue
		}
		projJSON, err := proj.ExecProjInfo(supported.Srs)
		if err != nil {
			log.Printf("Warning: failed to get proj info for %s: %v", supported.Srs, err)
			continue
		}
		result[int(srid)] = projJSON
	}

	return result
}

// styleOptions returns the styles a user can switch between, nothing when there's no real choice.
func (hm *htmlMaps) styleOptions(styles []config.MapStyle) []styleOption {
	if len(styles) < 2 {
		return nil
	}
	options := make([]styleOption, 0, len(styles))
	for _, ref := range styles {
		// config validation guarantees every referenced style exists in ogcApi.styles
		if style := hm.engine.Config.OgcAPI.Styles.GetStyle(ref.ID); style != nil {
			options = append(options, styleOption{ID: style.ID, Title: style.Title})
		}
	}

	return options
}

func getCollectionBreadcrumbs(collectionID string, title string) []engine.Breadcrumb {
	breadcrumbs := collectionsBreadcrumb
	breadcrumbs = append(breadcrumbs, []engine.Breadcrumb{
		{
			Name: title,
			Path: collectionsCrumb + collectionID,
		},
		{
			Name: "Maps",
			Path: collectionsCrumb + collectionID + "/map",
		},
	}...)

	return breadcrumbs
}

func getCollectionTitle(collectionID string, metadata *config.GeoSpatialCollectionMetadata) string {
	if metadata != nil && metadata.Title != nil {
		return *metadata.Title
	}

	return collectionID
}
