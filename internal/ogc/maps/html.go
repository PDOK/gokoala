package maps

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/engine"
	"github.com/PDOK/gokoala/internal/ogc/features"
	"github.com/PDOK/gokoala/internal/ogc/features/domain"
	"github.com/PDOK/gokoala/internal/ogc/features/proj"
	"github.com/twpayne/go-geom"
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

func (hm *htmlMaps) maps(w http.ResponseWriter, r *http.Request, format string, collection config.MapsCollection,
	request MapRequest) {

	var breadcrumbs []engine.Breadcrumb
	var pageContent *mapsPage
	if request.mapType == DatasetMap {
		breadcrumbs = []engine.Breadcrumb{{Name: "Maps", Path: "map"}}
		pageContent = &mapsPage{
			Dataset: true,
			StyleID: request.style,
			Title:   hm.engine.Config.Title,
			CRS:     string(request.resolved.crs),
			Bbox:    hm.getBbox(collection, request.resolved.bbox),
		}
	} else {
		style := collection.GetStyle(request.style)
		breadcrumbs, pageContent = hm.toViewerPage(collection, style, request.resolved.crs, request.resolved.bbox)
	}
	pageContent.SupportedSrs = hm.supportedSrs(request.mapType, collection)
	pageContent.ProjJSON = hm.projJSON
	pageContent.Transparent = request.transparent
	pageContent.Styles = hm.styleOptions(request.mapType, collection)
	pageContent.MMPerPixel = request.resolved.mmPerPixel
	if limits, err := hm.engine.Config.OgcAPI.Maps.Limits.ParameterLimits(); err == nil {
		pageContent.MinMMPerPixel = limits.MinMMPerPixel
		pageContent.MaxMMPerPixel = limits.MaxMMPerPixel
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

func (hm *htmlMaps) supportedSrs(mapType MapType, collection config.MapsCollection) []config.MapsSupportedSrs {
	if mapType == DatasetMap {
		return hm.engine.Config.OgcAPI.Maps.Dataset.SupportedSrs
	}

	return collection.SupportedSrs
}

// styleOptions returns the styles a user can switch between, nothing when there's no real choice.
func (hm *htmlMaps) styleOptions(mapType MapType, collection config.MapsCollection) []styleOption {
	var styles []config.MapStyle
	if mapType == DatasetMap {
		styles = hm.engine.Config.OgcAPI.Maps.Dataset.GetStyles()
	} else {
		styles = collection.GetStyles()
	}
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

func (hm *htmlMaps) toViewerPage(collection config.MapsCollection, style *config.MapStyle,
	crs domain.ContentCrs, bbox *geom.Bounds) ([]engine.Breadcrumb, *mapsPage) {
	title := getCollectionTitle(collection.GetID(), collection.GetMetadata())
	breadcrumbs := collectionsBreadcrumb
	breadcrumbs = append(breadcrumbs, []engine.Breadcrumb{
		{
			Name: title,
			Path: collectionsCrumb + collection.GetID(),
		},
		{
			Name: "Maps",
			Path: collectionsCrumb + collection.GetID() + "/map",
		},
	}...)

	page := &mapsPage{
		CollectionID: collection.GetID(),
		Title:        title,
		CRS:          string(crs),
		Bbox:         hm.getBbox(collection, bbox),
	}
	if style != nil {
		page.StyleID = style.ID
	}

	return breadcrumbs, page
}

func (hm *htmlMaps) getBbox(collection config.MapsCollection, bbox *geom.Bounds) string {
	if bbox != nil {
		return strings.Join([]string{
			strconv.FormatFloat(bbox.Min(0), 'f', -1, 64),
			strconv.FormatFloat(bbox.Min(1), 'f', -1, 64),
			strconv.FormatFloat(bbox.Max(0), 'f', -1, 64),
			strconv.FormatFloat(bbox.Max(1), 'f', -1, 64),
		}, ",")
	}
	if len(collection.Bbox) == 4 {
		return strings.Join(collection.Bbox, ",")
	}

	return strings.Join(hm.engine.Config.OgcAPI.Maps.DefaultMap.Bbox, ",")
}

func getCollectionTitle(collectionID string, metadata *config.GeoSpatialCollectionMetadata) string {
	if metadata != nil && metadata.Title != nil {
		return *metadata.Title
	}

	return collectionID
}
