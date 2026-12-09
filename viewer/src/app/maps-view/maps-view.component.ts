import {
  AfterViewInit,
  booleanAttribute,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Input,
  OnChanges,
  OnDestroy,
  inject,
  signal,
  numberAttribute,
} from '@angular/core'
import { NGXLogger } from 'ngx-logger'
import { Map as OLMap, View } from 'ol'
import { defaults as defaultControls } from 'ol/control'
import { Extent } from 'ol/extent'
import ImageLayer from 'ol/layer/Image'
import {
  addCoordinateTransforms,
  addEquivalentProjections,
  equivalent,
  get as getProjection,
  getPointResolution,
  getTransform,
  Projection,
} from 'ol/proj'
import OGCMapSource from 'ol/source/OGCMap'
import { getRijksdriehoek, initProj4WithTilesDefaults } from '../shared/model/map-projection'
import { NgChanges } from '../vectortile-view/vectortile-view.component'
import { BackgroundMap, brtLayer, osmLayer } from '../shared/model/background-map'

export type MapFormat = 'png' | 'jpeg'

const EPSG_PREFIX = 'EPSG:'
const EPSG_URI_PREFIX = 'http://www.opengis.net/def/crs/EPSG/0/'
const CRS84_URI = 'http://www.opengis.net/def/crs/OGC/1.3/CRS84'
const RD_NEW_SRID = '28992'
const DEFAULT_MM_PER_PIXEL = 0.28

@Component({
  selector: 'app-maps-view',
  templateUrl: './maps-view.component.html',
  styleUrls: ['./maps-view.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush,
  standalone: true,
})
export class MapsViewComponent implements OnChanges, AfterViewInit, OnDestroy {
  private readonly el: ElementRef = inject(ElementRef)
  private readonly logger = inject(NGXLogger)

  @Input() mapUrl!: string
  @Input() crs: string = EPSG_PREFIX + RD_NEW_SRID
  @Input() bbox: string | undefined
  @Input() format: MapFormat = 'png'
  @Input() backgroundMap: BackgroundMap = 'OSM'
  @Input({ transform: booleanAttribute }) transparent = true
  @Input({ transform: booleanAttribute }) showBackground = true
  @Input({ transform: (value: unknown) => numberAttribute(value, undefined) }) mmPerPixel: number | undefined
  @Input({ transform: (value: unknown) => numberAttribute(value, undefined) }) minScaleDenominator: number | undefined
  @Input({ transform: (value: unknown) => numberAttribute(value, undefined) }) maxScaleDenominator: number | undefined
  @Input() belowMinScaleMessage = 'Zoomed in beyond the minimum scale'
  @Input() aboveMaxScaleMessage = 'Zoomed out beyond the maximum scale'
  readonly scaleWarning = signal<string | undefined>(undefined)
  map = new OLMap({
    controls: defaultControls(),
  })
  private _viewInitialized = false
  private _projection: Projection | undefined

  ngOnChanges(changes: NgChanges<MapsViewComponent>) {
    if (changes.crs || changes.bbox) {
      this.initialize()
    } else if (
      changes.mapUrl ||
      changes.format ||
      changes.transparent ||
      changes.mmPerPixel ||
      changes.backgroundMap ||
      changes.showBackground
    ) {
      // only the layers change, keep the current view so the user stays where they are
      this.updateLayers()
    }
    if (
      changes.mmPerPixel ||
      changes.minScaleDenominator ||
      changes.maxScaleDenominator ||
      changes.belowMinScaleMessage ||
      changes.aboveMaxScaleMessage
    ) {
      this.updateScaleWarning()
    }
  }

  ngAfterViewInit() {
    this.map.setTarget(this.el.nativeElement.querySelector('.maps-area'))
    // prevent initialization if view isn't ready yet, depends on map#setTarget as defined above
    this._viewInitialized = true
    this.initialize()
  }

  ngOnDestroy() {
    this.map.setTarget(undefined)
  }

  private initialize() {
    if (!this._viewInitialized) {
      return
    }
    if (!this.mapUrl) {
      this.logger.error('No map-url was provided')
      return
    }
    const projection = this.getMapProjection(this.crs)
    if (!projection) {
      this.logger.error(`CRS ${this.crs} is not supported by the map viewer.`)
      return
    }
    this._projection = projection
    this.setLayers(projection)

    const view = new View({
      projection: projection,
      enableRotation: false,
    })
    this.map.setView(view)
    view.on('change:resolution', () => this.updateScaleWarning())
    const bbox = this.parseBbox(this.bbox)
    const extent = bbox && projection.getAxisOrientation().startsWith('ne') ? [bbox[1], bbox[0], bbox[3], bbox[2]] : bbox
    const initialExtent = extent ?? projection.getExtent()
    if (initialExtent) {
      view.fit(initialExtent, { size: this.map.getSize() })
    }
    this.updateScaleWarning()
  }

  private updateScaleWarning() {
    const view = this.map.getView()
    const resolution = view.getResolution()
    const center = view.getCenter()
    if (!this._projection || !resolution || !center) {
      this.scaleWarning.set(undefined)
      return
    }
    const metersPerPixel = getPointResolution(view.getProjection(), resolution, center, 'm')
    const scaleDenominator = Math.round((metersPerPixel * 1000) / (this.mmPerPixel ?? DEFAULT_MM_PER_PIXEL))
    if (this.minScaleDenominator !== undefined && scaleDenominator < this.minScaleDenominator) {
      this.scaleWarning.set(`${this.belowMinScaleMessage} (1 : ${scaleDenominator})`)
    } else if (this.maxScaleDenominator !== undefined && scaleDenominator > this.maxScaleDenominator) {
      this.scaleWarning.set(`${this.aboveMaxScaleMessage} (1 : ${scaleDenominator})`)
    } else {
      this.scaleWarning.set(undefined)
    }
  }

  private updateLayers() {
    if (!this._viewInitialized) {
      return
    }
    if (!this._projection) {
      this.initialize()
      return
    }
    this.setLayers(this._projection)
  }

  private setLayers(projection: Projection) {
    this.map.getLayers().clear()
    this.loadBackground(projection)
    this.map.addLayer(
      new ImageLayer({
        source: new OGCMapSource({
          url: this.mapUrl,
          projection: projection,
          params: { f: this.format, transparent: this.transparent, ...(this.mmPerPixel ? { 'mm-per-pixel': this.mmPerPixel } : {}) },
          hidpi: false,
          ratio: 1,
        }),
      })
    )
  }

  private loadBackground(projection: Projection) {
    if (!this.showBackground) {
      return
    }
    if (this.backgroundMap === 'BRT' && !equivalent(projection, getRijksdriehoek().projection)) {
      this.logger.warn(`The BRT background map is unavailable in CRS ${this.crs}.`)
      return
    }
    const layer = this.backgroundMap === 'BRT' ? brtLayer(getRijksdriehoek()) : osmLayer()
    this.map.addLayer(layer)
  }

  private getMapProjection(crs: string): Projection | undefined {
    if (crs === CRS84_URI) {
      return getProjection(CRS84_URI) ?? undefined
    }
    const srid = crs.startsWith(EPSG_URI_PREFIX) ? crs.substring(EPSG_URI_PREFIX.length) : crs.replace(EPSG_PREFIX, '')
    const uri = EPSG_URI_PREFIX + srid
    // register shared projection definitions (RD, ETRS89), normally only done by MapProjection
    initProj4WithTilesDefaults(this.logger)
    const existing = getProjection(uri)
    if (existing) {
      return existing
    }

    const epsgProjection = srid === RD_NEW_SRID ? getRijksdriehoek().projection : getProjection(EPSG_PREFIX + srid)
    if (!epsgProjection) {
      return undefined
    }
    // ol needs degrees, proj gives 'degree'
    const units = (epsgProjection.getUnits() as string) === 'degree' ? 'degrees' : epsgProjection.getUnits()
    const uriProjection = new Projection({
      code: uri,
      units: units,
      extent: epsgProjection.getExtent(),
      axisOrientation: epsgProjection.getAxisOrientation(),
      global: epsgProjection.isGlobal(),
      getPointResolution: epsgProjection.getPointResolutionFunc(),
    })
    addEquivalentProjections([epsgProjection, uriProjection])
    // Equivalent aliases do not inherit transforms to other projections.
    for (const code of ['EPSG:4326', 'EPSG:3857']) {
      addCoordinateTransforms(uriProjection, code, getTransform(epsgProjection, code), getTransform(code, epsgProjection))
    }
    return uriProjection
  }

  private parseBbox(bbox: string | undefined): Extent | undefined {
    if (!bbox) {
      return undefined
    }
    const extent = bbox.split(',').map(Number)
    if (extent.length !== 4 || extent.some(isNaN)) {
      this.logger.error(`Invalid bbox ${bbox} provided, expected minx,miny,maxx,maxy`)
      return undefined
    }
    return extent
  }
}
