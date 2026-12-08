package maps

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const relMap = "https://www.opengis.net/def/rel/ogc/1.0/map"

type stylesLink struct {
	Rel   string `json:"rel"`
	Type  string `json:"type"`
	Href  string `json:"href"`
	Title string `json:"title"`
}

func TestCollectionStyleLegend(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resources/legend.png":
			w.Header().Set("Content-Type", "image/png")
		case "/resources/landgebied.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
		default:
			engine.RenderProblem(engine.ProblemNotFound, w)
			return
		}
		_, _ = w.Write([]byte("legend"))
	}))
	defer remote.Close()
	remoteURL, err := url.Parse(remote.URL + "/resources")
	require.NoError(t, err)

	for _, tt := range []struct {
		name        string
		resources   *config.Resources
		legend      string
		contentType string
	}{
		{name: "local PNG", resources: &config.Resources{Directory: new("internal/ogc/styles/testdata/resources")}, legend: "legend.png", contentType: "image/png"},
		{name: "remote PNG", resources: &config.Resources{URL: &config.URL{URL: remoteURL}}, legend: "legend.png", contentType: "image/png"},
		{name: "local SVG", resources: &config.Resources{Directory: new("examples/resources")}, legend: "landgebied.svg", contentType: "image/svg+xml"},
		{name: "remote SVG", resources: &config.Resources{URL: &config.URL{URL: remoteURL}}, legend: "landgebied.svg", contentType: "image/svg+xml"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine(t, newMockWMS(t).URL)
			e.Config.Resources = tt.resources
			e.Config.OgcAPI.Styles.GetStyle(testStyle).Legend = &tt.legend
			NewMaps(e)

			list := doGet(e.Router, "/collections/"+testCollection+"/styles", "application/json")
			require.Equal(t, http.StatusOK, list.Code)
			assert.Contains(t, list.Body.String(), "/collections/"+testCollection+"/styles/"+testStyle+"/legend")
			var body stylesResponse
			require.NoError(t, json.Unmarshal(list.Body.Bytes(), &body))
			require.Len(t, body.Styles, 1)
			assert.Contains(t, body.Styles[0].Links, stylesLink{
				Rel:   "https://www.opengis.net/def/rel/ogc/1.0/legend",
				Type:  tt.contentType,
				Href:  e.Config.BaseURL.String() + "/collections/" + testCollection + "/styles/" + testStyle + "/legend",
				Title: "Legend for Test style",
			})
			rr := doGet(e.Router, "/collections/"+testCollection+"/styles/"+testStyle+"/legend", "")
			require.Equal(t, http.StatusOK, rr.Code)
			assert.Contains(t, rr.Header().Get("Content-Type"), tt.contentType)
			assert.Equal(t, http.StatusNotFound, doGet(e.Router, "/collections/"+testCollection+"/styles/unknown/legend", "").Code)
			assert.Equal(t, http.StatusNotFound, doGet(e.Router, "/collections/unknown/styles/"+testStyle+"/legend", "").Code)
			e.Config.OgcAPI.Styles.GetStyle(testStyle).Legend = nil
			assert.Equal(t, http.StatusNotFound, doGet(e.Router, "/collections/"+testCollection+"/styles/"+testStyle+"/legend", "").Code)
		})
	}
}

type stylesResponse struct {
	Links   []stylesLink `json:"links"`
	Default string       `json:"default"`
	Styles  []struct {
		ID    string       `json:"id"`
		Title string       `json:"title"`
		Links []stylesLink `json:"links"`
	} `json:"styles"`
}

func TestStylesDescLinks(t *testing.T) {
	router := newTestRouter(t, newMockWMS(t).URL, nil)

	rr := doGet(router, "/collections/"+testCollection+"/styles", "application/json")
	require.Equal(t, http.StatusOK, rr.Code)

	var stylesRes stylesResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &stylesRes))
	assert.Equal(t, testStyle, stylesRes.Default)
	require.Len(t, stylesRes.Styles, 1)
	assert.Equal(t, testStyle, stylesRes.Styles[0].ID)
	assert.Equal(t, "Test style", stylesRes.Styles[0].Title)

	var mapLinks []stylesLink
	var styleLinks []stylesLink
	for _, link := range stylesRes.Styles[0].Links {
		assert.NotEqual(t, "https://www.opengis.net/def/rel/ogc/1.0/legend", link.Rel)
		if link.Rel == relMap {
			mapLinks = append(mapLinks, link)
		}
		if link.Rel == "stylesheet" || link.Rel == "describedby" {
			styleLinks = append(styleLinks, link)
		}
	}
	require.Len(t, styleLinks, 2)
	require.NotEmpty(t, mapLinks, "style must have a link with rel %s", relMap)
	for _, link := range mapLinks {
		assert.Contains(t, link.Href, "/collections/"+testCollection+"/styles/"+testStyle+"/map")
		assert.NotEmpty(t, link.Type)
		assert.Contains(t, link.Title, "Test style as ")
	}
}

func TestStylesFormatsAndErrors(t *testing.T) {
	router := newTestRouter(t, newMockWMS(t).URL, nil)

	tests := []struct {
		name            string
		path            string
		accept          string
		wantStatus      int
		wantContentType string
	}{
		{
			name:            "JSON",
			path:            "/collections/" + testCollection + "/styles",
			accept:          "application/json",
			wantStatus:      http.StatusOK,
			wantContentType: "application/json",
		},
		{
			name:            "HTML",
			path:            "/collections/" + testCollection + "/styles?f=html",
			wantStatus:      http.StatusOK,
			wantContentType: "text/html",
		},
		{
			name:       "unknown collection",
			path:       "/collections/does-not-exist/styles",
			accept:     "application/json",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "image format isn't supported on the styles resource",
			path:       "/collections/" + testCollection + "/styles?f=png",
			wantStatus: http.StatusNotAcceptable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := doGet(router, tt.path, tt.accept)

			assert.Equal(t, tt.wantStatus, rr.Code)
			if tt.wantContentType != "" {
				assert.Contains(t, rr.Header().Get("Content-Type"), tt.wantContentType)
			}
		})
	}
}
