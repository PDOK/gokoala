package config

import (
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapsCollection_GetStyles(t *testing.T) {
	tests := []struct {
		name       string
		collection MapsCollection
		want       []MapStyle
	}{
		{
			name:       "no layers",
			collection: MapsCollection{ID: "c"},
			want:       nil,
		},
		{
			name: "layer without styles",
			collection: MapsCollection{ID: "c", Layers: []MapLayer{
				{ID: "l1"},
			}},
			want: nil,
		},
		{
			name: "only styles shared by all layers are returned",
			collection: MapsCollection{ID: "c", Layers: []MapLayer{
				{ID: "l1", Styles: []MapStyle{{ID: "a", BackendStyleName: "A"}, {ID: "c"}}},
				{ID: "l2", Styles: []MapStyle{{ID: "a"}, {ID: "b"}, {ID: "c"}}},
			}},
			want: []MapStyle{{ID: "a", BackendStyleName: "A"}, {ID: "c"}},
		},
		{
			name: "no shared styles",
			collection: MapsCollection{ID: "c", Layers: []MapLayer{
				{ID: "l1", Styles: []MapStyle{{ID: "a"}}},
				{ID: "l2", Styles: []MapStyle{{ID: "b"}}},
			}},
			want: nil,
		},
		{
			name: "layer without styles means no shared styles",
			collection: MapsCollection{ID: "c", Layers: []MapLayer{
				{ID: "l1", Styles: []MapStyle{{ID: "a"}}},
				{ID: "l2"},
			}},
			want: nil,
		},
		{
			name: "order of first appearance",
			collection: MapsCollection{ID: "c", Layers: []MapLayer{
				{ID: "l1", Styles: []MapStyle{{ID: "z"}, {ID: "a"}}},
			}},
			want: []MapStyle{{ID: "z"}, {ID: "a"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.collection.GetStyles())
		})
	}
}

func TestMapStyle_BackendStyleNameRequired(t *testing.T) {
	v := validator.New()
	require.NoError(t, v.RegisterValidation(lowercaseID, LowercaseID))

	require.Error(t, v.Struct(MapStyle{ID: "a"}))
	require.NoError(t, v.Struct(MapStyle{ID: "a", BackendStyleName: "a"}))
}

func TestValidateMapCollections_StyleIDs(t *testing.T) {
	coll := func(id, styleID string) MapsCollection {
		return MapsCollection{
			ID:           id,
			SupportedSrs: []MapsSupportedSrs{{Srs: "EPSG:28992"}},
			Layers:       []MapLayer{{ID: "l", Styles: []MapStyle{{ID: styleID}}}},
		}
	}

	c := &Config{OgcAPI: OgcAPI{
		Styles: &OgcAPIStyles{SupportedStyles: []Style{
			{ID: "x", Formats: []StyleFormat{{Format: "sld10"}}},
			{ID: "c", Formats: []StyleFormat{{Format: "sld10"}}},
			{ID: "b_c", Formats: []StyleFormat{{Format: "sld10"}}},
		}},
		Maps: &OgcAPIMaps{DefaultMap: DefaultMap{CRS: "EPSG:28992"}},
	}}
	c.OgcAPI.Maps.Collections = []MapsCollection{coll("a", "x"), coll("b", "x")}
	require.NoError(t, validateMapCollections(c))

	c.OgcAPI.Maps.Collections = []MapsCollection{coll("a_b", "c"), coll("a", "b_c")}
	require.NoError(t, validateMapCollections(c))
}
