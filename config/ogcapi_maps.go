package config

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// +kubebuilder:object:generate=true
// +kubebuilder:validation:XValidation:rule="has(self.dataset) || (has(self.collections) && size(self.collections) > 0)",message="configure a dataset or at least one collection"
type OgcAPIMaps struct {
	// Basemap to use in embedded viewer on the HTML pages.
	// +kubebuilder:default="OSM"
	// +kubebuilder:validation:Enum=OSM;BRT
	// +optional
	Basemap string `yaml:"basemap,omitempty" json:"basemap,omitempty" default:"OSM" validate:"oneof=OSM BRT"`

	// Backend used to render maps.
	Backend *MapsBackend `yaml:"backend" json:"backend" validate:"required"`

	// Limits on map dimensions and request parameters.
	// +optional
	// +kubebuilder:default={}
	Limits MapsLimits `yaml:"limits,omitempty" json:"limits,omitempty"`

	// Default map view used when request parameters are omitted.
	DefaultMap DefaultMap `yaml:"defaultMap" json:"defaultMap" validate:"required"`

	// Dataset to be served as a map through this API.
	// +optional
	Dataset *MapsDataset `yaml:"dataset,omitempty" json:"dataset,omitempty"`

	// Collections to be served as maps through this API.
	// +optional
	Collections MapsCollections `yaml:"collections,omitempty" json:"collections,omitempty" validate:"omitempty,dive"`
}

// +kubebuilder:object:generate=true
type MapsLimits struct {
	// Maximum map width in pixels.
	// +optional
	// +kubebuilder:default=4000
	// +kubebuilder:validation:Minimum=1
	MaxWidth int `yaml:"maxWidth,omitempty" json:"maxWidth,omitempty" default:"4000" validate:"gt=0"`

	// Maximum map height in pixels.
	// +optional
	// +kubebuilder:default=4000
	// +kubebuilder:validation:Minimum=1
	MaxHeight int `yaml:"maxHeight,omitempty" json:"maxHeight,omitempty" default:"4000" validate:"gt=0"`

	// Inclusive minimum scale denominator.
	// +optional
	// +kubebuilder:default="1000"
	MinScaleDenominator string `yaml:"minScaleDenominator,omitempty" json:"minScaleDenominator,omitempty" default:"1000"`
	// Inclusive maximum scale denominator.
	// +optional
	// +kubebuilder:default="5000000"
	MaxScaleDenominator string `yaml:"maxScaleDenominator,omitempty" json:"maxScaleDenominator,omitempty" default:"5000000"`

	// Inclusive minimum pixel size in millimeters.
	// +optional
	// +kubebuilder:default="0.07"
	MinMMPerPixel string `yaml:"minMmPerPixel,omitempty" json:"minMmPerPixel,omitempty" default:"0.07"`
	// Inclusive maximum pixel size in millimeters.
	// +optional
	// +kubebuilder:default="1.12"
	MaxMMPerPixel string `yaml:"maxMmPerPixel,omitempty" json:"maxMmPerPixel,omitempty" default:"1.12"`
}

// +kubebuilder:object:generate:false
type MapSource interface {
	// GetStyle Style by ID, or nil when not present
	GetStyle(styleID string) *MapStyle

	// GetStyles Styles shared by all layers
	GetStyles() []MapStyle

	// GetSupportedSrs Coordinate reference systems the map can be rendered in
	GetSupportedSrs() []MapsSupportedSrs
}

// +kubebuilder:object:generate=true
type MapsDataset struct {
	// Geographic extent of the dataset. CRS84 is used when srs is omitted.
	Extent *Extent `yaml:"extent" json:"extent" validate:"required"`

	// Layers included in the dataset, in rendering order.
	// +kubebuilder:validation:MinItems=1
	Layers []MapLayer `yaml:"layers" json:"layers" validate:"required,min=1,dive"`

	// List of supported CRS for the dataset.
	// +kubebuilder:validation:MinItems=1
	SupportedSrs []MapsSupportedSrs `yaml:"supportedSrs" json:"supportedSrs" validate:"required,min=1,dive"`
}

func (d *MapsDataset) GetStyle(styleID string) *MapStyle {
	return getMapStyle(d.Layers, styleID)
}

func (d *MapsDataset) GetStyles() []MapStyle {
	return getMapStyles(d.Layers)
}

func (d *MapsDataset) GetSupportedSrs() []MapsSupportedSrs {
	return d.SupportedSrs
}

type MapsCollections []MapsCollection

// ContainsID check if a given collection - by ID - exists.
func (csm MapsCollections) ContainsID(id string) bool {
	for _, coll := range csm {
		if coll.ID == id {
			return true
		}
	}
	return false
}

func (o *OgcAPIMaps) Defaults() {
	if o.DefaultMap.MMPerPixel == "" {
		o.DefaultMap.MMPerPixel = "0.28"
	}
}

// IsDatasetStyle reports whether the dataset references a style.
func (o *OgcAPIMaps) IsDatasetStyle(id string) bool {
	return o != nil && o.Dataset != nil && o.Dataset.GetStyle(id) != nil
}

// IsCollectionStyle reports whether a collection layer references a style.
func (o *OgcAPIMaps) IsCollectionStyle(id string) bool {
	if o == nil {
		return false
	}
	for _, collection := range o.Collections {
		if collection.GetStyle(id) != nil {
			return true
		}
	}
	return false
}

// IsCollectionOnlyStyle reports whether a style is used only by collection layers.
func (o *OgcAPIMaps) IsCollectionOnlyStyle(id string) bool {
	return o.IsCollectionStyle(id) && !o.IsDatasetStyle(id)
}

// CollectionHasStyle reports whether a collection references a style.
func (o *OgcAPIMaps) CollectionHasStyle(collectionID, styleID string) bool {
	if o == nil {
		return false
	}
	for _, collection := range o.Collections {
		if collection.ID == collectionID {
			return collection.GetStyle(styleID) != nil
		}
	}
	return false
}

type MapParameterLimits struct {
	MinScaleDenominator float64
	MaxScaleDenominator float64
	MinMMPerPixel       float64
	MaxMMPerPixel       float64
}

func (o *MapsLimits) ParameterLimits() (MapParameterLimits, error) {
	var limits MapParameterLimits
	for _, field := range []struct {
		name  string
		value string
		dest  *float64
	}{
		{"minScaleDenominator", o.MinScaleDenominator, &limits.MinScaleDenominator},
		{"maxScaleDenominator", o.MaxScaleDenominator, &limits.MaxScaleDenominator},
		{"minMmPerPixel", o.MinMMPerPixel, &limits.MinMMPerPixel},
		{"maxMmPerPixel", o.MaxMMPerPixel, &limits.MaxMMPerPixel},
	} {
		value, err := strconv.ParseFloat(field.value, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
			return MapParameterLimits{}, fmt.Errorf("maps limits.%s must be a finite positive number, got %q", field.name, field.value)
		}
		*field.dest = value
	}
	if limits.MinScaleDenominator > limits.MaxScaleDenominator {
		return MapParameterLimits{}, errors.New("maps limits.minScaleDenominator must not exceed maxScaleDenominator")
	}
	if limits.MinMMPerPixel > limits.MaxMMPerPixel {
		return MapParameterLimits{}, errors.New("maps limits.minMmPerPixel must not exceed maxMmPerPixel")
	}
	return limits, nil
}

func (o *MapsLimits) MaxPixels() int64 {
	return int64(o.MaxWidth) * int64(o.MaxHeight)
}

// +kubebuilder:object:generate=true
type DefaultMap struct {
	// CRS of the default map view.
	// +kubebuilder:validation:Pattern=`^EPSG:\d+$`
	CRS string `yaml:"crs" json:"crs" validate:"required,startswith=EPSG:"`

	// Width of the map image in pixels. Defaults to 1024.
	// +optional
	// +kubebuilder:default=1024
	// +kubebuilder:validation:Minimum=1
	Width int `yaml:"width,omitempty" json:"width,omitempty" default:"1024" validate:"gt=0"`

	// Height of the map image in pixels. Defaults to 768.
	// +optional
	// +kubebuilder:default=768
	// +kubebuilder:validation:Minimum=1
	Height int `yaml:"height,omitempty" json:"height,omitempty" default:"768" validate:"gt=0"`

	// Bounding box of the default map view.
	// +kubebuilder:validation:MinItems=4
	// +kubebuilder:validation:MaxItems=4
	Bbox []string `yaml:"bbox" json:"bbox" validate:"required,len=4,dive,numeric"`

	// Size of a rendering pixel in millimeters. Defaults to 0.28.
	// OGC API Maps Display Resolution conformance requires 0.28 when
	// mm-per-pixel is omitted. Overriding this default breaks that conformance.
	// +optional
	// +kubebuilder:default="0.28"
	// +kubebuilder:validation:Pattern=`^\d*\.?\d+$`
	MMPerPixel string `yaml:"mmPerPixel,omitempty" json:"mmPerPixel,omitempty" validate:"numeric"`
}

func (dm *DefaultMap) MMPerPixelValue() (float64, error) {
	if err := validateMMPerPixel(dm.MMPerPixel); err != nil {
		return 0, err
	}
	return strconv.ParseFloat(dm.MMPerPixel, 64)
}

// +kubebuilder:object:generate=true
type MapsCollection struct { //nolint:recvcheck
	// Unique ID of the collection.
	// +kubebuilder:validation:Pattern=`^[a-z0-9"]([a-z0-9_-]*[a-z0-9"]+|)$`
	ID string `yaml:"id" json:"id" validate:"required,lowercase_id"`

	// Metadata describing the collection contents.
	// +optional
	Metadata *GeoSpatialCollectionMetadata `yaml:"metadata,omitempty" json:"metadata,omitempty"`

	// Links from/to this collection
	// +optional
	Links *CollectionLinks `yaml:"links,omitempty" json:"links,omitempty"`

	// Layers included in this collection.
	// +kubebuilder:validation:MinItems=1
	Layers []MapLayer `yaml:"layers" json:"layers" validate:"required,min=1,dive"`

	// List of supported CRS for this collection.
	// +kubebuilder:validation:MinItems=1
	SupportedSrs []MapsSupportedSrs `yaml:"supportedSrs" json:"supportedSrs" validate:"required,min=1,dive"`

	// Bounding box of this collection.
	// +optional
	// +kubebuilder:validation:MinItems=4
	// +kubebuilder:validation:MaxItems=4
	Bbox []string `yaml:"bbox,omitempty" json:"bbox,omitempty" validate:"omitempty,len=4,dive,numeric"`
}

func (cm MapsCollection) GetID() string {
	return cm.ID
}

func (cm MapsCollection) GetMetadata() *GeoSpatialCollectionMetadata {
	return cm.Metadata
}

func (cm MapsCollection) GetLinks() *CollectionLinks {
	return cm.Links
}

func (cm MapsCollection) Merge(other GeoSpatialCollection) GeoSpatialCollection {
	cm.Metadata = mergeMetadata(cm, other)
	cm.Links = mergeLinks(cm, other)
	return cm
}

func (cm MapsCollection) GetStyle(styleID string) *MapStyle {
	return getMapStyle(cm.Layers, styleID)
}

func (cm MapsCollection) GetStyles() []MapStyle {
	return getMapStyles(cm.Layers)
}

func (cm MapsCollection) GetSupportedSrs() []MapsSupportedSrs {
	return cm.SupportedSrs
}

func getMapStyle(layers []MapLayer, styleID string) *MapStyle {
	for _, layer := range layers {
		for _, style := range layer.Styles {
			if style.ID == styleID {
				return &style
			}
		}
	}

	return nil
}

func getMapStyles(layers []MapLayer) []MapStyle {
	if len(layers) == 0 {
		return nil
	}

	var result []MapStyle
	for _, style := range layers[0].Styles {
		if slices.ContainsFunc(result, func(s MapStyle) bool { return s.ID == style.ID }) {
			continue
		}
		sharedByAll := true
		for _, layer := range layers[1:] {
			if !slices.ContainsFunc(layer.Styles, func(s MapStyle) bool { return s.ID == style.ID }) {
				sharedByAll = false
				break
			}
		}
		if sharedByAll {
			result = append(result, style)
		}
	}

	return result
}

// +kubebuilder:object:generate=true
type MapsSupportedSrs struct {
	// Supported coordinate reference system.
	// +kubebuilder:validation:Pattern=`^EPSG:\d+$`
	Srs string `yaml:"srs" json:"srs" validate:"required,startswith=EPSG:"`
}

// +kubebuilder:object:generate=true
type MapLayer struct {
	// Unique ID of the layer within this collection.
	// +kubebuilder:validation:Pattern=`^[a-z0-9"]([a-z0-9_-]*[a-z0-9"]+|)$`
	ID string `yaml:"id" json:"id" validate:"required,lowercase_id"`

	// Layer name advertised by the backend service.
	Name string `yaml:"name" json:"name" validate:"required"`

	// Human-friendly title of the layer.
	// +optional
	Title string `yaml:"title,omitempty" json:"title,omitempty"`

	// Styles advertised by the backend service for this layer.
	// +optional
	Styles []MapStyle `yaml:"styles,omitempty" json:"styles,omitempty" validate:"dive"`
}

// +kubebuilder:object:generate=true
type MapStyle struct {
	// Unique ID of the style within this layer. Must not contain "__".
	// +kubebuilder:validation:Pattern=`^[a-z0-9"]([a-z0-9_-]*[a-z0-9"]+|)$`
	ID string `yaml:"id" json:"id" validate:"required,lowercase_id"`

	// Style name advertised by the backend service.
	BackendStyleName string `yaml:"backendStyleName" json:"backendStyleName" validate:"required"`
}

func validateMapCollections(c *Config) error {
	var errMessages []string
	collectionIDs := make(map[string]struct{})
	for _, collection := range c.OgcAPI.Maps.Collections {
		if _, exists := collectionIDs[collection.ID]; exists {
			errMessages = append(errMessages, fmt.Sprintf("duplicate maps collection ID '%s'", collection.ID))
		}
		collectionIDs[collection.ID] = struct{}{}

		scope := fmt.Sprintf("maps collection %q", collection.ID)
		errMessages = append(errMessages, validateMapSupportedSrs(collection.SupportedSrs, c.OgcAPI.Maps.DefaultMap.CRS, scope)...)
		errMessages = append(errMessages, validateMapLayers(collection.Layers, scope)...)
		errMessages = append(errMessages, validateCollectionStyles(c, collection)...)
	}

	if len(errMessages) > 0 {
		return fmt.Errorf("invalid config provided:\n%v", errMessages)
	}
	return nil
}

func validateMapSupportedSrs(supportedSrs []MapsSupportedSrs, defaultCRS, scope string) []string {
	var errMessages []string
	defaultCode, defaultErr := parseMapEPSGCode(defaultCRS)
	supported := false
	for _, srs := range supportedSrs {
		code, err := parseMapEPSGCode(srs.Srs)
		if err != nil {
			errMessages = append(errMessages, fmt.Sprintf("invalid supported CRS for %s: %v", scope, err))
			continue
		}
		if defaultErr == nil && code == defaultCode {
			supported = true
		}
	}
	if defaultErr == nil && !supported {
		errMessages = append(errMessages, fmt.Sprintf("default map CRS %q must be supported by %s", defaultCRS, scope))
	}
	return errMessages
}

func validateMapLayers(layers []MapLayer, scope string) []string {
	var errMessages []string
	layerIDs := make(map[string]struct{})
	for _, layer := range layers {
		if _, exists := layerIDs[layer.ID]; exists {
			errMessages = append(errMessages, fmt.Sprintf("duplicate layer ID %q in %s", layer.ID, scope))
		}
		layerIDs[layer.ID] = struct{}{}

		styleIDs := make(map[string]struct{})
		for _, style := range layer.Styles {
			if strings.Contains(style.ID, StyleProjectionDelimiter) {
				errMessages = append(errMessages, fmt.Sprintf("style ID %q in layer %q of %s must not contain '%s'", style.ID, layer.ID, scope, StyleProjectionDelimiter))
			}
			if _, exists := styleIDs[style.ID]; exists {
				errMessages = append(errMessages, fmt.Sprintf("duplicate style ID %q in layer %q of %s", style.ID, layer.ID, scope))
			}
			styleIDs[style.ID] = struct{}{}
		}
	}
	return errMessages
}

func validateMapDataset(c *Config) error {
	maps := c.OgcAPI.Maps
	if maps.Dataset == nil {
		if len(maps.Collections) == 0 {
			return errors.New("maps must configure a dataset or at least one collection")
		}
		return nil
	}

	dataset := maps.Dataset
	var errMessages []string
	scope := "maps dataset"
	errMessages = append(errMessages, validateMapSupportedSrs(dataset.SupportedSrs, maps.DefaultMap.CRS, scope)...)
	errMessages = append(errMessages, validateMapLayers(dataset.Layers, scope)...)
	if dataset.Extent != nil {
		bboxScope := "dataset extent bbox"
		if err := validateBbox(dataset.Extent.Bbox, bboxScope); err != nil {
			errMessages = append(errMessages, err.Error())
		}
		if dataset.Extent.Srs != "" {
			if _, err := parseMapEPSGCode(dataset.Extent.Srs); err != nil {
				errMessages = append(errMessages, fmt.Sprintf("invalid dataset extent CRS: %v", err))
			}
		}
	}

	errMessages = append(errMessages, validateDatasetStyles(c)...)
	if len(errMessages) > 0 {
		return fmt.Errorf("invalid config provided:\n%v", errMessages)
	}
	return nil
}

// validateDatasetStyles checks style references, consistency across layers, and projected Tiles ID conflicts.
func validateDatasetStyles(c *Config) []string {
	dataset := c.OgcAPI.Maps.Dataset
	layers := dataset.Layers
	errMessages := validateMapStyleReferences(c.OgcAPI.Styles, layers, "maps dataset")
	styleIDs := make(map[string]struct{})
	for _, layer := range layers {
		for _, style := range layer.Styles {
			styleIDs[style.ID] = struct{}{}
		}
	}
	for _, layer := range layers {
		for styleID := range styleIDs {
			if !slices.ContainsFunc(layer.Styles, func(style MapStyle) bool { return style.ID == styleID }) {
				errMessages = append(errMessages, fmt.Sprintf("style %q is missing from maps dataset layer %q", styleID, layer.ID))
			}
		}
	}
	errMessages = append(errMessages, validateDatasetStyleIDs(c, styleIDs)...)
	return errMessages
}

func validateCollectionStyles(c *Config, collection MapsCollection) []string {
	scope := fmt.Sprintf("maps collection %q", collection.ID)
	return validateMapStyleReferences(c.OgcAPI.Styles, collection.Layers, scope)
}

func validateMapStyleReferences(styles *OgcAPIStyles, layers []MapLayer, scope string) []string {
	var errMessages []string
	for _, layer := range layers {
		for _, ref := range layer.Styles {
			style := styles.GetStyle(ref.ID)
			if style == nil {
				errMessages = append(errMessages, fmt.Sprintf("style %q referenced by %s layer %q is not configured in ogcApi.styles", ref.ID, scope, layer.ID))
			}
		}
	}
	return errMessages
}

// validateDatasetStyleIDs checks dataset style IDs against projected Tiles style IDs.
func validateDatasetStyleIDs(c *Config, styleIDs map[string]struct{}) []string {
	var errMessages []string
	if c.OgcAPI.Tiles == nil || c.OgcAPI.Styles == nil {
		return nil
	}
	for styleID := range styleIDs {
		for _, tileStyle := range c.OgcAPI.Styles.SupportedStyles {
			if !tileStyle.HasFormat("mapbox") {
				continue
			}
			// Check for collisions between Maps dataset styles and Tiles styles.
			for _, projection := range c.OgcAPI.Tiles.GetProjections() {
				advertised := tileStyle.ID + StyleProjectionDelimiter + strings.ToLower(AllTileProjections[projection.Srs])
				if styleID == advertised {
					errMessages = append(errMessages, fmt.Sprintf("maps dataset style ID %q conflicts with projected Tiles style %q", styleID, advertised))
				}
			}
		}
	}
	return errMessages
}

func validateMapDefaults(dm DefaultMap) error {
	bboxScope := "default map bbox"
	return errors.Join(
		validateMMPerPixel(dm.MMPerPixel),
		validateMapCRS(dm.CRS),
		validateBbox(dm.Bbox, bboxScope),
	)
}

func validateBbox(bbox []string, scope string) error {
	if len(bbox) != 4 {
		return fmt.Errorf("%s must contain four coordinates", scope)
	}
	var coordinates [4]float64
	for index, coordinate := range bbox {
		value, err := strconv.ParseFloat(coordinate, 64)
		if err != nil {
			return fmt.Errorf("invalid %s coordinate %q: %w", scope, coordinate, err)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("%s coordinate %q must be finite", scope, coordinate)
		}
		coordinates[index] = value
	}
	width := coordinates[2] - coordinates[0]
	height := coordinates[3] - coordinates[1]
	if width <= 0 || height <= 0 || math.IsInf(width, 0) || math.IsInf(height, 0) {
		return fmt.Errorf("%s must have finite positive extents", scope)
	}
	ratio := width / height
	if ratio <= 0 || math.IsInf(ratio, 0) {
		return fmt.Errorf("%s must have a finite positive aspect ratio", scope)
	}
	return nil
}

func validateMapCRS(crs string) error {
	_, err := parseMapEPSGCode(crs)
	if err != nil {
		return fmt.Errorf("invalid default map CRS: %w", err)
	}
	return nil
}

func parseMapEPSGCode(crs string) (int, error) {
	code, found := strings.CutPrefix(crs, "EPSG:")
	if !found || code == "" || strings.Trim(code, "0123456789") != "" {
		return 0, fmt.Errorf("expected EPSG CRS with a positive numeric code, got %q", crs)
	}
	value, err := strconv.Atoi(code)
	if err != nil {
		return 0, fmt.Errorf("invalid EPSG code in %q: %w", crs, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("EPSG code must be positive, got %q", crs)
	}
	return value, nil
}

func validateMapLimits(o *OgcAPIMaps) error {
	var errMessages []string
	largestSafeWidth := int64(math.MaxInt64) / int64(o.Limits.MaxHeight)
	if int64(o.Limits.MaxWidth) > largestSafeWidth {
		errMessages = append(errMessages, "maps maxWidth times maxHeight exceeds the maximum supported pixel count")
	}
	if o.DefaultMap.Width > o.Limits.MaxWidth {
		errMessages = append(errMessages, fmt.Sprintf("maps defaultMap.width must not exceed maxWidth (%d)", o.Limits.MaxWidth))
	}
	if o.DefaultMap.Height > o.Limits.MaxHeight {
		errMessages = append(errMessages, fmt.Sprintf("maps defaultMap.height must not exceed maxHeight (%d)", o.Limits.MaxHeight))
	}
	limits, err := o.Limits.ParameterLimits()
	if err != nil {
		errMessages = append(errMessages, err.Error())
	} else if value, err := o.DefaultMap.MMPerPixelValue(); err != nil {
		errMessages = append(errMessages, err.Error())
	} else if value < limits.MinMMPerPixel || value > limits.MaxMMPerPixel {
		errMessages = append(errMessages, "maps defaultMap.mmPerPixel must be within the configured mm-per-pixel limits")
	}
	if len(errMessages) > 0 {
		return fmt.Errorf("invalid config provided:\n%v", errMessages)
	}
	return nil
}

func validateMMPerPixel(mmPerPixel string) error {
	value, err := strconv.ParseFloat(mmPerPixel, 64)
	if err != nil {
		return fmt.Errorf("invalid mmPerPixel '%s' in default map: %w", mmPerPixel, err)
	}

	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return fmt.Errorf("mmPerPixel in default map must be finite and positive, got '%s'", mmPerPixel)
	}

	return nil
}
