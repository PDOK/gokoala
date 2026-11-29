package maps

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/engine"
	"github.com/PDOK/gokoala/internal/ogc/features/domain"
	"github.com/go-chi/chi/v5"
)

func (m *Maps) Maps() http.HandlerFunc {
	return m.mapHandler(CollectionMap)
}

func (m *Maps) DatasetMaps() http.HandlerFunc {
	return m.mapHandler(DatasetMap)
}

func (m *Maps) mapHandler(mapType MapType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var collection config.MapsCollection
		var supportedSrs []config.MapsSupportedSrs
		var style *config.MapStyle
		styleID := chi.URLParam(r, "styleId")

		switch mapType {
		case DatasetMap:
			dataset := m.engine.Config.OgcAPI.Maps.Dataset
			supportedSrs = dataset.SupportedSrs
			style = dataset.GetStyle(styleID)
		case CollectionMap:
			collectionID := chi.URLParam(r, "collectionId")
			var ok bool
			collection, ok = m.configuredCollections[collectionID]
			if !ok {
				handleCollectionNotFound(w, collectionID)
				return
			}
			supportedSrs = collection.SupportedSrs
			style = collection.GetStyle(styleID)
		default:
			log.Printf("invalid map type %q", mapType)
			engine.RenderProblem(engine.ProblemServerError, w)
			return
		}
		if styleID != "" && style == nil {
			handleStyleNotFound(w, styleID)
			return
		}

		url := mapsURL{
			baseURL: *m.engine.Config.BaseURL.URL,
			params:  r.URL.Query(),
		}

		supportedCrs, err := getSupportedCrs(supportedSrs)
		if err != nil {
			log.Printf("invalid supported map CRSs: %v", err)
			engine.RenderProblem(engine.ProblemServerError, w)
			return
		}

		request, err := url.parse(supportedCrs)
		if err != nil {
			engine.RenderProblem(engine.ProblemBadRequest, w, err.Error())
			return
		}

		request.mapType = mapType
		if mapType == CollectionMap {
			request.collection = collection.ID
		}
		request.style = styleID

		if err := m.validateAndResolveMapRequest(&request); err != nil {
			switch {
			case errors.Is(err, ErrMapTooLarge):
				engine.RenderProblem(engine.ProblemRequestEntityTooLarge, w, err.Error())
			default:
				engine.RenderProblem(engine.ProblemBadRequest, w, err.Error())
			}
			return
		}

		m.serveMap(w, r, collection, request)
	}
}

func (m *Maps) validateAndResolveMapRequest(request *MapRequest) error {
	if err := request.validateParamCombinations(); err != nil {
		return err
	}
	if err := request.resolveValues(m.engine.Config.OgcAPI.Maps.DefaultMap); err != nil {
		return err
	}
	return request.validateResolved(m.engine.Config.OgcAPI.Maps)
}

func (m *Maps) serveMap(w http.ResponseWriter, r *http.Request, collection config.MapsCollection, request MapRequest) {
	format := m.engine.CN.NegotiateFormatWithDefault(r, engine.FormatPNG)
	switch format {
	case engine.FormatHTML:
		// TODO Implement HTML rendering for dataset maps
		if request.mapType == DatasetMap {
			handleFormatNotSupported(w, format)
			return
		}
		m.html.maps(w, r, format, collection, request)
	case engine.FormatJPEG, engine.FormatPNG:
		request.format = format
		m.image.renderMapsImage(w, r, request)
	default:
		handleFormatNotSupported(w, format)
	}
}

func handleCollectionNotFound(w http.ResponseWriter, collectionID string) {
	msg := fmt.Sprintf("collection %s doesn't exist in this features service", collectionID)
	log.Println(msg)
	engine.RenderProblem(engine.ProblemNotFound, w, msg)
}

func handleStyleNotFound(w http.ResponseWriter, styleID string) {
	msg := fmt.Sprintf("style %s doesn't exist in this features service", styleID)
	log.Println(msg)
	engine.RenderProblem(engine.ProblemNotFound, w, msg)
}

func handleFormatNotSupported(w http.ResponseWriter, format string) {
	msg := fmt.Sprintf("format %s is not supported", format)
	log.Println(msg)
	engine.RenderProblem(engine.ProblemNotAcceptable, w, msg)
}

func getDefaultCrs(defaultMap config.DefaultMap) (domain.ContentCrs, error) {
	srid, err := domain.EpsgToSrid(defaultMap.CRS)
	if err != nil {
		return "", err
	}

	return srid.ToContentCrs(), nil
}

func getSupportedCrs(configuredSrs []config.MapsSupportedSrs) ([]domain.ContentCrs, error) {
	supported := []domain.ContentCrs{domain.ContentCrs(domain.WGS84CrsURI)}
	for _, configured := range configuredSrs {
		srid, err := domain.EpsgToSrid(configured.Srs)
		if err != nil {
			return nil, fmt.Errorf("invalid supported CRS %q: %w", configured.Srs, err)
		}
		supported = append(supported, srid.ToContentCrs())
	}
	return supported, nil
}
