package maps

import (
	"net/http"

	"github.com/PDOK/gokoala/internal/engine"
	"github.com/go-chi/chi/v5"
)

func (m *Maps) Legend() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		collectionID := chi.URLParam(r, "collectionId")
		collection, ok := m.configuredCollections[collectionID]
		if !ok {
			handleCollectionNotFound(w, collectionID)
			return
		}

		styleID := chi.URLParam(r, "styleId")
		if collection.GetStyle(styleID) == nil {
			handleStyleNotFound(w, styleID)
			return
		}
		style := m.engine.Config.OgcAPI.Styles.GetStyle(styleID)
		if style == nil || !style.HasLegend() {
			engine.RenderProblem(engine.ProblemNotFound, w, "no legend configured for style "+styleID)
			return
		}
		m.engine.ServeResource(w, r, *style.Legend)
	}
}
