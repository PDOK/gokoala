package maps

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/engine"
	"github.com/PDOK/gokoala/internal/ogc/features/domain"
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
	engine *engine.Engine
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
}

// newHTMLMaps render the requested as HTML or Markdown
func newHTMLMaps(e *engine.Engine) *htmlMaps {
	e.ParseTemplate(mapsHTMLKey)

	e.ParseTemplate(mapsMDKey)

	return &htmlMaps{
		engine: e,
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
	for _, style := range styles {
		options = append(options, styleOption{ID: style.ID, Title: style.Title})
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
