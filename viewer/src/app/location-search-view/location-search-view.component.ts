import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  EventEmitter,
  HostListener,
  inject,
  Input,
  OnChanges,
  OnDestroy,
  OnInit,
  Output,
  signal,
  SimpleChanges,
  ViewChild,
} from '@angular/core'
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms'
import {
  catchError,
  debounceTime,
  distinctUntilChanged,
  filter,
  map,
  Observable,
  of,
  startWith,
  Subject,
  switchMap,
  takeUntil,
  tap,
} from 'rxjs'
import Tooltip from 'bootstrap/js/dist/tooltip'
import { CollectionsService } from '../shared/services/collections.service'
import { AsyncPipe, NgClass, UpperCasePipe } from '@angular/common'
import { PropertyValuePipe } from './property-value.pipe'
import { CollectionSettingsComponent } from './collection-settings/collection-settings.component'
import { FeatureGeoJSON, FeatureService } from '../shared/services/feature.service'
import { HighlightPipe } from './highlight.pipe'
import { HttpErrorResponse } from '@angular/common/http'

interface LocationForm {
  location: FormControl<string | null>
}

@Component({
  selector: 'app-location-search-view',
  imports: [ReactiveFormsModule, AsyncPipe, PropertyValuePipe, NgClass, CollectionSettingsComponent, HighlightPipe, UpperCasePipe],
  templateUrl: './location-search-view.component.html',
  styleUrl: './location-search-view.component.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LocationSearchViewComponent implements OnInit, AfterViewInit, OnDestroy, OnChanges {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef)

  @ViewChild('collectionsSettingsButton') private collectionsSettingsButton!: ElementRef<HTMLButtonElement>
  private collectionSettingsTooltip?: Tooltip

  @Input() projection: string = 'http://www.opengis.net/def/crs/OGC/1.3/CRS84'

  @Input() placeholderText = 'Search by location'
  @Input() noResultsText = 'No results found'
  @Input() searchingText = 'Searching...'
  @Input() relevanceText = 'Relevance'
  @Input() collectionsText = 'Collections'
  @Input() searchHelpText = 'Search query must be at least three characters long.'
  @Input() noCollectionsSelectedText = 'A minimum of one collection must be selected.'
  @Input() collectionSettingsTooltipText = 'Choose which collections to search and how relevant each one is.'
  @Input() set bbox(val: string | undefined) {
    this.setBboxUrlParam(val)
    this._bbox = val
  }

  get bbox() {
    return this._bbox
  }

  @Output() locationSelected = new EventEmitter<string[]>()
  @Output() queryUpdated = new EventEmitter<string>()

  form!: FormGroup<LocationForm>
  features$?: Observable<FeatureGeoJSON[]>

  query: string = ''
  readonly MIN_QUERY_LENGTH = 2
  searchParams: { [key: string]: number } = {}

  searchOpen = signal(false)
  searching = signal(false)
  collectionSettingsOpen = signal(false)
  hasSearchParams = signal(true)
  confirmedFeature = signal<FeatureGeoJSON | null>(null)

  hasError = signal(false)
  errorMessage = signal('')

  hasSearched$!: Observable<boolean>
  collectionTitles$!: Observable<Map<string, string>>

  private readonly _featureService = inject(FeatureService)
  private readonly _collectionsService = inject(CollectionsService)
  private _bbox?: string = undefined
  private _destroy$ = new Subject<void>()
  private _confirmedHrefs: string[] = []
  private _latestFeatures: FeatureGeoJSON[] = []

  ngOnInit() {
    const url = new URL(window.location.href)
    this.query = url.searchParams.get('q') || ''
    this.form = new FormGroup<LocationForm>({
      location: new FormControl(this.query),
    })

    this.collectionTitles$ = this._collectionsService.getCollections().pipe(
      catchError((e: unknown) => {
        const res = e as HttpErrorResponse
        this.hasError.set(true)
        this.errorMessage.set(res.error.detail)
        this.hasSearchParams.set(false)
        return of([])
      }),
      map(collections => new Map(collections.map(c => [c.id, c.title]))),
      takeUntil(this._destroy$)
    )
    this.initLocationListener()
  }

  ngAfterViewInit() {
    this.initCollectionSettingsTooltip()
  }

  ngOnChanges(changes: SimpleChanges) {
    if (!changes['projection']?.isFirstChange() && changes['projection']?.currentValue !== changes['projection']?.previousValue) {
      this.form.controls.location.patchValue('', { emitEvent: true })
    }
    if (changes['collectionSettingsTooltipText'] && !changes['collectionSettingsTooltipText'].isFirstChange()) {
      this.initCollectionSettingsTooltip()
    }
  }

  private initCollectionSettingsTooltip() {
    this.collectionSettingsTooltip?.dispose()
    this.collectionSettingsTooltip = new Tooltip(this.collectionsSettingsButton.nativeElement, {
      title: this.collectionSettingsTooltipText,
      placement: 'bottom',
      fallbackPlacements: ['top'],
      container: 'body',
      animation: false,
    })
  }

  initLocationListener() {
    const featureTrigger$ = this.form.controls.location.valueChanges.pipe(
      startWith(this.query),
      distinctUntilChanged(),
      tap(val => {
        this.query = val || ''
        this.hasError.set(false)
        this.errorMessage.set('')
        this.storeQuery()
      }),
      filter(value => value !== null && value.length >= this.MIN_QUERY_LENGTH && this.hasSearchParams()),
      tap(() => this.searching.set(true)),
      debounceTime(200)
    )

    this.features$ = featureTrigger$.pipe(
      switchMap(val => this.searchFeatures(val)),
      tap(features => {
        this._latestFeatures = features
        this.searching.set(false)
      }),
      takeUntil(this._destroy$)
    )

    this.hasSearched$ = this.form.controls.location.valueChanges.pipe(
      startWith(this.query),
      map(value => value !== null && value.length >= this.MIN_QUERY_LENGTH)
    )
  }

  onFormChange($event: { [p: string]: number }) {
    this.hasSearchParams.update(() => {
      return Object.keys($event).length > 0
    })
    this.searchParams = $event
    this.queryUpdated.emit()
  }

  selectFeature(feature: FeatureGeoJSON) {
    this.locationSelected.emit(feature.properties?.['href'] as string[])
  }

  confirmFeature(feature: FeatureGeoJSON) {
    this.selectFeature(feature)
    this.confirmedFeature.set(feature)
    this._confirmedHrefs = feature.properties?.['href']
    if (feature.properties?.['display_name']) {
      this.form.controls.location.setValue(feature.properties?.['display_name'], { emitEvent: false })
      this.query = feature.properties?.['display_name']
    }
    this.storeQuery()
    this.closeSearch()
  }

  confirmFirstFeature() {
    if (this._latestFeatures.length > 0) {
      this.confirmFeature(this._latestFeatures[0])
    }
  }

  revertToConfirmed() {
    this.locationSelected.emit(this._confirmedHrefs)
  }

  focusResult(index: number, event: Event) {
    event.preventDefault()
    event.stopPropagation()
    const items = this.host.nativeElement.querySelectorAll<HTMLElement>('[role="option"] button')
    items[index]?.focus()
  }

  focusInput(event: Event) {
    event.preventDefault()
    event.stopPropagation()
    this.host.nativeElement.querySelector<HTMLElement>('#search-input')?.focus()
  }

  openSearchIfNot() {
    if (!this.searchOpen()) this.searchOpen.set(true)
  }

  closeSearch() {
    this.searchOpen.set(false)
  }

  toggleCollectionSettings() {
    this.collectionSettingsOpen.update(val => !val)
    this.collectionSettingsTooltip?.hide()
  }

  private storeQuery() {
    const url = new URL(window.location.href)
    url.searchParams.set('q', this.query)
    history.pushState({}, '', url.toString())
    this.queryUpdated.emit()
  }

  private setBboxUrlParam(val: string | undefined) {
    const url = new URL(window.location.href)
    if (val) url.searchParams.set('bbox', val)
    else url.searchParams.delete('bbox')
    history.replaceState({}, '', url.toString())
  }

  @HostListener('document:mousedown', ['$event'])
  onGlobalMouseDown(ev: MouseEvent) {
    const root = this.host.nativeElement
    const target = ev.target as Node | null
    if (target && !root.contains(target)) {
      this.closeSearch()
    }
  }

  // Close on Escape
  @HostListener('document:keydown.escape')
  onEscape() {
    this.closeSearch()
    this.collectionSettingsTooltip?.hide()
  }

  ngOnDestroy() {
    this.collectionSettingsTooltip?.dispose()
    this._destroy$.next()
  }

  private searchFeatures(val: string | null): Observable<FeatureGeoJSON[]> {
    return this._featureService.queryFeatures(val || '', this.searchParams, this.projection, this.bbox).pipe(
      catchError((err: unknown) => {
        const res = err as HttpErrorResponse
        this.searching.set(false)
        this.hasError.set(true)
        this.errorMessage.set(res.error.detail)
        return of([])
      })
    )
  }
}
