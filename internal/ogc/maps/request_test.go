package maps

import (
	"testing"

	"github.com/PDOK/gokoala/config"
	"github.com/PDOK/gokoala/internal/ogc/features/domain"
	"github.com/stretchr/testify/require"
	"github.com/twpayne/go-geom"
)

func TestValidateParamLimitErrors(t *testing.T) {
	limits := config.MapsLimits{
		MinScaleDenominator: "1000", MaxScaleDenominator: "2000",
		MinMMPerPixel: "0.1", MaxMMPerPixel: "0.9",
	}
	for _, tt := range []struct {
		name      string
		requested MapViewParameters
		wantError string
	}{
		{"scale below minimum", MapViewParameters{scaleDenominator: 999}, "scale-denominator 999 is below minimum (1000)"},
		{"scale above maximum", MapViewParameters{scaleDenominator: 2001}, "scale-denominator 2001 exceeds maximum (2000)"},
		{"pixel size below minimum", MapViewParameters{mmPerPixel: 0.09}, "mm-per-pixel 0.09 is below minimum (0.1)"},
		{"pixel size above maximum", MapViewParameters{mmPerPixel: 1}, "mm-per-pixel 1 exceeds maximum (0.9)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := MapRequest{requested: tt.requested}
			require.EqualError(t, request.validateParamLimits(limits), tt.wantError)
		})
	}
}

func TestMapRequestResolutionPreservesRequested(t *testing.T) {
	for _, tt := range []struct {
		name      string
		requested MapViewParameters
		want      MapViewParameters
		defaults  *config.DefaultMap
	}{
		{
			name: "all defaults",
			want: MapViewParameters{crs: rd28992URI, bboxSRID: 28992,
				bbox:  geom.NewBounds(geom.XY).Set(10000, 300000, 280000, 620000),
				width: 800, height: 600, mmPerPixel: 0.28},
		},
		{
			name: "explicit values and distorted view unchanged",
			requested: MapViewParameters{crs: rd28992URI, bboxSRID: 28992,
				bbox: geom.NewBounds(geom.XY).Set(0, 0, 200, 100), width: 100, height: 100, mmPerPixel: 0.254},
			want: MapViewParameters{crs: rd28992URI, bboxSRID: 28992,
				bbox: geom.NewBounds(geom.XY).Set(0, 0, 200, 100), width: 100, height: 100, mmPerPixel: 0.254},
		},
		{
			name: "CRS84 input to EPSG4326 native axis order",
			requested: MapViewParameters{crs: crsEPSG4326URI,
				bbox: geom.NewBounds(geom.XY).Set(4, 50, 6, 51), width: 123},
			want: MapViewParameters{crs: crsEPSG4326URI, bboxSRID: 4326,
				bbox: geom.NewBounds(geom.XY).Set(50, 4, 51, 6), width: 123, height: 62, mmPerPixel: 0.28},
		},
		{
			name: "EPSG4326 input to CRS84",
			requested: MapViewParameters{crs: crs84URI, bboxSRID: 4326,
				bbox: geom.NewBounds(geom.XY).Set(50, 4, 51, 6), height: 345},
			want: MapViewParameters{crs: crs84URI, bboxSRID: domain.WGS84SRID,
				bbox: geom.NewBounds(geom.XY).Set(4, 50, 6, 51), width: 690, height: 345, mmPerPixel: 0.28},
		},
		{
			name: "default bbox reprojected to requested CRS",
			defaults: &config.DefaultMap{CRS: "EPSG:4326", Bbox: []string{"50", "4", "51", "6"},
				Width: 800, Height: 600, MMPerPixel: "0.28"},
			requested: MapViewParameters{crs: crs84URI},
			want: MapViewParameters{crs: crs84URI, bboxSRID: domain.WGS84SRID,
				bbox: geom.NewBounds(geom.XY).Set(4, 50, 6, 51), width: 800, height: 600, mmPerPixel: 0.28},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defaults := mapsConfig.DefaultMap
			if tt.defaults != nil {
				defaults = *tt.defaults
			}
			request := MapRequest{requested: tt.requested}
			var originalBBox *geom.Bounds
			if tt.requested.bbox != nil {
				b := tt.requested.bbox
				originalBBox = geom.NewBounds(geom.XY).Set(b.Min(0), b.Min(1), b.Max(0), b.Max(1))
			}
			require.NoError(t, request.resolveValues(defaults))
			require.Equal(t, tt.requested, request.requested)
			require.Equal(t, originalBBox, request.requested.bbox)
			require.Equal(t, tt.want, request.resolved)
			if originalBBox != nil {
				require.NotSame(t, request.requested.bbox, request.resolved.bbox)
			}
			require.NoError(t, request.resolveValues(defaults))
			require.Equal(t, tt.want, request.resolved, "repeated resolution must start from requested values")
			request.requested.mmPerPixel = 0.127
			require.NoError(t, request.resolveValues(defaults))
			require.InDelta(t, 0.127, request.resolved.mmPerPixel, 1e-9)
		})
	}
}

func TestDimensionsAtScale(t *testing.T) {
	bbox := geom.NewBounds(geom.XY).Set(154500, 462500, 155500, 463500)
	for _, tt := range []struct {
		scale, mmPerPixel float64
		want              int
	}{
		{10000, 0.28, 357},
		{10000, 0.56, 179},
		{1e300, 0.28, 1},
	} {
		width, height, err := dimensionsAtScale(bbox, "EPSG:28992", tt.scale, tt.mmPerPixel)
		require.NoError(t, err)
		require.Equal(t, tt.want, width)
		require.Equal(t, tt.want, height)
	}
	_, _, err := dimensionsAtScale(bbox, "EPSG:28992", 1e-300, 0.28)
	require.ErrorIs(t, err, errDimensionOverflow)
}
