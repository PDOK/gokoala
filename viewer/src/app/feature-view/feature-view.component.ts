import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  inject,
  signal,
} from '@angular/core'
import { Feature, MapBrowserEvent, Map as OLMap, Overlay, View } from 'ol'
import { FeatureLike } from 'ol/Feature'
import { defaults as defaultControls } from 'ol/control'

import { PanIntoViewOptions } from 'ol/Overlay'
import { FitOptions } from 'ol/View'
import { Extent, getCenter, getTopLeft } from 'ol/extent'
import { Geometry } from 'ol/geom'
import { fromExtent } from 'ol/geom/Polygon'
import { Tile, Vector as VectorLayer } from 'ol/layer'
import TileLayer from 'ol/layer/Tile'
import { get as getProjection, getPointResolution, Projection, transform } from 'ol/proj'
import { OSM, Vector as VectorSource, WMTS as WMTSSource } from 'ol/source'
import { Circle, Fill, Stroke, Style, Text } from 'ol/style'
import WMTSTileGrid from 'ol/tilegrid/WMTS'
import { environment } from 'src/environments/environment'
import { DataUrl, defaultMapping, FeatureService, ProjectionMapping } from '../shared/services/feature.service'
import { getRijksdriehoek, initProj4WithDynamicCrs } from '../shared/model/map-projection'
import { NgChanges } from '../vectortile-view/vectortile-view.component'
import { BoxControl, emitBox } from './boxcontrol'
import { FullBoxControl } from './fullboxcontrol'
import { Types as BrowserEventType } from 'ol/MapBrowserEventType'
import { Options as TextOptions } from 'ol/style/Text'
import { NGXLogger } from 'ngx-logger'
import { catchError, finalize, from, mergeMap, of, Subject, Subscription, takeUntil } from 'rxjs'
import { CrsMap } from '../shared/model/crs-map'

/** Coerces a data-bound value (typically a string) to a boolean. */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function coerceBooleanProperty(value: any): boolean {
  return value != null && `${value}` !== 'false'
}

export function exhaustiveGuard(_value: never): never {
  throw new Error(`ERROR! Reached forbidden guard function with unexpected value: ${JSON.stringify(_value)}`)
}
const AMERSFOORT_CENTER = [155000, 463000]
export type BackgroundMap = 'BRT' | 'OSM'
export enum InitialView {
  HIDDEN = 'HIDDEN',
  VISIBLE = 'VISIBLE',
}

@Component({
  selector: 'app-feature-view',
  templateUrl: './feature-view.component.html',
  styleUrls: ['./feature-view.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush,
  standalone: true,
})
export class FeatureViewComponent implements OnChanges, AfterViewInit, OnDestroy {
  private readonly el = inject(ElementRef)
  private readonly featureService = inject(FeatureService)
  private readonly logger = inject(NGXLogger)

  private _showBoundingBoxButton: boolean = true
  initial: boolean = true

  @Input() set showBoundingBoxButton(showBox) {
    this._showBoundingBoxButton = coerceBooleanProperty(showBox)
    this.showButtons()
  }
  get showBoundingBoxButton() {
    return this._showBoundingBoxButton
  }
  private _showFillExtentButton: boolean = false
  @Input() set showFillExtentButton(showBox) {
    this._showFillExtentButton = coerceBooleanProperty(showBox)
    this.showButtons()
  }
  get showFillExtentButton() {
    return this._showFillExtentButton
  }
  @Input() itemUrls: string[] = []
  private _projection: ProjectionMapping = defaultMapping

  @Input() backgroundMap: BackgroundMap = 'OSM'
  @Input() minFitScale: number = 1000
  @Input() maxFitScale: number | undefined = undefined
  @Input() fillColor: string = 'rgba(0,0,255)'
  @Input() strokeColor: string = '#3399CC'
  @Input() mode: 'default' | 'auto' = 'default'
  @Input() initialView: InitialView = InitialView.HIDDEN
  private _crsMap: CrsMap = {}
  @Input() set crsMap(value: CrsMap | string) {
    this._crsMap = typeof value === 'string' ? JSON.parse(value) : value
  }
  get crsMap(): CrsMap {
    return this._crsMap
  }
  @Input()
  labelField = undefined
  @Input() labelOptions: string | undefined = undefined

  @Input() set projection(value: string) {
    this._projection = this.featureService.getProjectionMapping(value)
  }

  @Output() box = new EventEmitter<string>()
  @Output() activeFeature = new EventEmitter<FeatureLike>()
  mapHeight = 400
  mapWidth = 600

  map: OLMap = this.getMap()
  private _view: View = new View({
    projection: this._projection.visualProjection,
    zoom: 4,
  })
  features: FeatureLike[] = []
  loading = signal(false)

  private _featureProjection: Projection | undefined
  private _initializedItemUrls: string[] | undefined
  private _initializationQueued = false
  private _loadSub?: Subscription
  private _listenersAdded = false
  private _featuresLoaded = false

  private _destroy$ = new Subject<void>()

  private getMap(): OLMap {
    return new OLMap({
      view: this._view,
      controls: [],
    })
  }

  private init() {
    if (this._initializationQueued) {
      return
    }
    this._initializationQueued = true
    queueMicrotask(() => {
      this._initializationQueued = false
      this.initialize()
    })
  }

  private initialize() {
    if (this._initializedItemUrls === this.itemUrls) {
      return
    }
    this._initializedItemUrls = this.itemUrls
    initProj4WithDynamicCrs(this._crsMap, this.logger)
    this.mapWidth = this.el.nativeElement.offsetWidth * 0.99
    const maxViewportHeight = window.innerHeight * 0.7
    this.mapHeight = Math.max(maxViewportHeight, 300)
    const mapElm: HTMLElement = this.el.nativeElement.querySelector('#featuremap')
    this.map.setTarget(mapElm)
    this.features = []
    // Capture projection at call-time to avoid race conditions with CRS switches
    const dataMapping = this._projection
    const featuresUrls: DataUrl[] = this.itemUrls.map(itemUrl => ({ url: itemUrl, dataMapping }))

    this._loadSub?.unsubscribe()
    if (!this._listenersAdded) {
      this._listenersAdded = true
      this.addFeatureEmit()
    }
    this.loading.set(true)
    this._loadSub = from(featuresUrls)
      .pipe(
        mergeMap(dataUrl =>
          this.featureService.getFeatures(dataUrl).pipe(
            catchError((e: unknown) => {
              this.logger.error('Error loading features', e)
              return of([])
            })
          )
        ),
        takeUntil(this._destroy$),
        finalize(() => this.loading.set(false))
      )
      .subscribe(data => {
        this.features = [...this.features, ...data]
        this.map.getLayers().clear()
        this._featureProjection = getProjection(dataMapping.visualProjection as string) ?? undefined
        this.changeView()
        this.loadFeatures(this.features)
        this.loadBackground()
        this._featuresLoaded = true
      })
  }

  ngAfterViewInit() {
    if (this.initialView === InitialView.VISIBLE) {
      this.viewToCenter()
    }
    this.changeMode()
  }

  changeMode() {
    this.features = []
    this.showButtons()
  }

  viewToCenter() {
    this.init()
    this._view = new View({
      projection: getRijksdriehoek().projection,
      center: AMERSFOORT_CENTER,
      zoom: 2.5,
    })
    this.map.setView(this._view)
    this.loadBackground()
  }

  showButtons() {
    this.map.getControls().clear()
    defaultControls({
      attribution: false,
      zoom: true,
    }).forEach(x => this.map.addControl(x))
    if (this.mode === 'default') {
      if (this._showBoundingBoxButton) {
        this.map.addControl(new BoxControl(this.box, {}))
      }
      if (this._showFillExtentButton) {
        this.map.addControl(new FullBoxControl(this.box, {}))
      }
    }
  }

  ngOnChanges(changes: NgChanges<FeatureViewComponent>) {
    if (
      changes.itemUrls?.previousValue !== changes.itemUrls?.currentValue ||
      changes.projection?.previousValue !== changes.projection?.currentValue
    ) {
      if (changes.itemUrls?.currentValue) {
        this.init()
      } else if (changes.projection?.currentValue) {
        this.changeView()
      }
    }

    if (changes.mode?.previousValue !== changes.mode?.currentValue) {
      this.changeMode()
    }
  }

  loadBackground() {
    switch (this.backgroundMap) {
      case 'OSM': {
        const osm = new TileLayer({
          source: new OSM(),
        })
        this.map.addLayer(osm)
        return
      }
      case 'BRT': {
        this.map.addLayer(this.brtLayer(getRijksdriehoek()))
        return
      }

      default: {
        exhaustiveGuard(this.backgroundMap)
      }
    }
  }

  loadFeatures(features: FeatureLike[]) {
    if (!features.length) return
    const vsource = new VectorSource({
      features: features,
    }) as VectorSource<Feature<Geometry>>

    this.map.addLayer(
      new VectorLayer({
        source: vsource,
        style: feature => this.getStyle(feature),
        zIndex: 10,
      })
    )
    // features.length is checked above, so the source is non-empty and getExtent() cannot return null here
    const extent = vsource.getExtent()!
    if (this.mode === 'default') {
      if (features.length > 0) {
        if (features.length < 3) {
          this.setViewExtent(extent, 10)
        } else {
          this.setViewExtent(extent, 1.05)
        }
      }
    } else {
      if (this.initial) {
        this.setViewExtent(extent, 1)
        this.initial = false
      }
    }
  }

  getStyle(feature: FeatureLike) {
    const fill = new Fill({
      color: this.fillColor,
    })
    const stroke = new Stroke({
      color: this.strokeColor,
      width: 1.25,
    })

    let text: Text | undefined
    if (this.labelField) {
      if (this.labelOptions != undefined) {
        const opt = JSON.parse(this.labelOptions) as TextOptions
        text = new Text(opt)
        text.setText(feature.get(this.labelField))
      } else {
        text = new Text({ text: feature.get(this.labelField) })
      }
    }

    return [
      new Style({
        image: new Circle({
          fill: fill,
          stroke: stroke,
          radius: 5,
        }),
        fill: fill,
        stroke: stroke,
        text: text,
      }),
    ]
  }

  changeView() {
    const currentProjection = this._view.getProjection()
    const newProjection = getProjection(this._projection.visualProjection)
    if (!currentProjection || !newProjection) {
      throw new Error('New projection is not defined')
    }
    if (this._featureProjection && this._featureProjection.getCode() !== newProjection?.getCode()) {
      this.features.forEach(f => (f as Feature<Geometry>).getGeometry()?.transform(this._featureProjection, newProjection))
      this._featureProjection = newProjection ?? undefined
    }
    const throwUndefinedError = (msg: string) => {
      throw new Error(msg)
    }
    const currentResolution = this._view.getResolution() ?? throwUndefinedError('Current resolution is not defined')
    const currentCenter = this._view.getCenter() ?? transform([155000, 463000], getRijksdriehoek().projection, currentProjection) // transform amersfoort center properly
    const newCenter = transform(currentCenter, currentProjection, newProjection) ?? [0, 0]
    const currentRotation = this._view.getRotation() ?? 0
    const currentMPU = currentProjection?.getMetersPerUnit() ?? throwUndefinedError('Current meters-per-unit is not defined')
    const newMPU = newProjection?.getMetersPerUnit() ?? throwUndefinedError('New meters-per-unit is not defined')
    const currentPointResolution = getPointResolution(currentProjection, 1 / currentMPU, currentCenter, 'm') * currentMPU
    const newPointResolution = getPointResolution(newProjection, 1 / newMPU, newCenter, 'm') * newMPU
    const newResolution = (currentResolution * currentPointResolution) / newPointResolution
    this._view = new View({
      center: newCenter,
      resolution: newResolution,
      rotation: currentRotation,
      projection: newProjection,
    })

    this.map.setView(this._view)
  }

  setViewExtent(extent: Extent, scale: number) {
    const fitOptions: FitOptions = {
      size: this.map.getSize(),
      minResolution: this.getResolutionForScale(this.minFitScale),
    }

    const geom = fromExtent(extent)
    geom.scale(scale)
    this._view.fit(geom, fitOptions)
    if (this.maxFitScale) {
      const res = Math.min(this._view.getResolution()!, this.getResolutionForScale(this.maxFitScale))
      this._view.setResolution(res)
    }
    this.map.setView(this._view)
  }

  brtLayer(p: { projection: Projection; resolutions: number[]; matrixIds: string[] }) {
    return new Tile({
      source: new WMTSSource({
        attributions: 'Kaartgegevens: &copy; <a href="https://www.kadaster.nl">Kadaster</a>',
        url: environment.brt.backgroundUrl,
        layer: 'grijs',
        matrixSet: p.projection.getCode(),
        format: 'image/png',
        projection: p.projection,
        tileGrid: new WMTSTileGrid({
          origin: getTopLeft(p.projection.getExtent()),
          resolutions: p.resolutions,
          matrixIds: p.matrixIds,
        }),
        style: 'default',
        wrapX: false,
      }),
    })
  }

  addFeatureEmit() {
    const tooltipContainer = this.el.nativeElement.querySelector("[id='tooltip']")
    tooltipContainer.style.visibility = 'hidden'
    const tooltipContent = this.el.nativeElement.querySelector("[id='tooltip-content']")
    const tooltip = new Overlay({
      element: tooltipContainer,
      autoPan: {
        duration: 250,
      } as PanIntoViewOptions,
    })

    this.map.addOverlay(tooltip)
    let eventType: BrowserEventType = 'pointermove'
    if (this.labelField) {
      eventType = 'click'
    }
    this.map.on(eventType, (evt: MapBrowserEvent) => {
      this.map.forEachFeatureAtPixel(
        evt.pixel,
        (feature: FeatureLike) => {
          if (feature) {
            const featureId = feature.getId()
            if (featureId) {
              tooltipContent.innerHTML = this.itemUrls
                .map((itemsUrl, i) => {
                  const baseUrl = new URL(itemsUrl)
                  // A relative URL replaces the last path segment of the base URL: for .../items we must keep
                  // 'items', for a single feature URL (.../items/{id}) we only replace the feature ID.
                  const encodedId = encodeURIComponent(featureId)
                  const relative = baseUrl.pathname.endsWith('/items') ? `items/${encodedId}` : encodedId
                  const link = new URL(relative, baseUrl).href
                  const hasMany = this.itemUrls.length > 1
                  return `<a href="${link}">${featureId}  ${hasMany ? `[${i + 1}]` : ''}</a>${hasMany ? '<br />' : ''}`
                })
                .join('')
              const f = feature.getGeometry()
              if (f) {
                tooltip.setPosition(getCenter(f.getExtent()))

                if (!this.labelField) {
                  tooltipContainer.style.visibility = 'visible'
                }
              }
              this.activeFeature.emit(feature)
            }
          }
        },
        { hitTolerance: 3 }
      )
    })

    this.map.on('moveend', () => {
      const size = this.map.getSize()
      const extent = this.map.getView().calculateExtent(size)
      const polygon = fromExtent(extent) as Geometry
      if (this.mode === 'auto' && this._featuresLoaded) {
        emitBox(this.map, polygon, this.box)
      }
    })
  }

  getResolutionForScale(scale: number): number {
    const view = this.map.getView()
    const dpi = 96
    const inchesPerMeter = 39.3701
    const center = view.getCenter()
    if (!center) {
      throw new Error('No centre for view')
    }
    const pointResolution = getPointResolution(view.getProjection(), 1, center)
    const resolution = scale / (pointResolution * inchesPerMeter * dpi)
    return parseFloat(resolution.toFixed(6))
  }

  ngOnDestroy() {
    this._destroy$.next()
    this._destroy$.complete()
  }
}
