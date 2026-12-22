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

func (m *Maps) DatasetMaps() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m.handleMap(w, r, DatasetMap, "", m.engine.Config.OgcAPI.Maps.Dataset)
	}
}

func (m *Maps) CollectionMaps() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		collectionID := chi.URLParam(r, "collectionId")
		collection, ok := m.configuredCollections[collectionID]
		if !ok {
			handleCollectionNotFound(w, collectionID)
			return
		}
		m.handleMap(w, r, CollectionMap, collection.ID, collection)
	}
}

func (m *Maps) handleMap(w http.ResponseWriter, r *http.Request, mapType MapType, collectionID string, source config.MapSource) {
	styleID := chi.URLParam(r, "styleId")
	if styleID != "" && source.GetStyle(styleID) == nil {
		handleStyleNotFound(w, styleID)
		return
	}

	supportedCrs, err := getSupportedCrs(source)
	if err != nil {
		log.Printf("invalid supported map CRSs: %v", err)
		engine.RenderProblem(engine.ProblemServerError, w)
		return
	}

	url := mapsURL{baseURL: *m.engine.Config.BaseURL.URL, params: r.URL.Query()}
	request, err := url.parse(supportedCrs)
	if err != nil {
		engine.RenderProblem(engine.ProblemBadRequest, w, err.Error())
		return
	}
	request.mapType = mapType
	request.collection = collectionID
	request.style = styleID

	if err = m.validateAndResolveMapRequest(&request); err != nil {
		problem := engine.ProblemBadRequest
		if errors.Is(err, ErrMapTooLarge) {
			problem = engine.ProblemRequestEntityTooLarge
		}
		engine.RenderProblem(problem, w, err.Error())
		return
	}

	m.serveMap(w, r, source, request)
}

func (m *Maps) validateAndResolveMapRequest(request *MapRequest) error {
	if err := request.validateParamCombinations(); err != nil {
		return err
	}
	if err := request.validateParamLimits(m.engine.Config.OgcAPI.Maps.Limits); err != nil {
		return err
	}
	if err := request.resolveValues(m.engine.Config.OgcAPI.Maps.DefaultMap); err != nil {
		return err
	}
	return request.validateResolved(m.engine.Config.OgcAPI.Maps.Limits)
}

func (m *Maps) serveMap(w http.ResponseWriter, r *http.Request, source config.MapSource, request MapRequest) {
	format := m.engine.CN.NegotiateFormatWithDefault(r, engine.FormatPNG)
	switch format {
	case engine.FormatHTML:
		m.html.maps(w, r, format, source, request)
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

func getSupportedCrs(source config.MapSource) ([]domain.ContentCrs, error) {
	supported := []domain.ContentCrs{domain.ContentCrs(domain.WGS84CrsURI)}
	for _, configured := range source.GetSupportedSrs() {
		srid, err := domain.EpsgToSrid(configured.Srs)
		if err != nil {
			return nil, fmt.Errorf("invalid supported CRS %q: %w", configured.Srs, err)
		}
		supported = append(supported, srid.ToContentCrs())
	}
	return supported, nil
}
