import { provideHttpClient } from '@angular/common/http'
import type { AxeResults, Result } from 'axe-core'
import { createOutputSpy, MountResponse } from 'cypress/angular'
import { Map as OLMap } from 'ol'
import { FeatureViewComponent } from 'src/app/feature-view/feature-view.component'
import 'cypress-network-idle'
import { LoggerModule, NgxLoggerLevel } from 'ngx-logger'
import { FeatureService } from 'src/app/shared/services/feature.service'
import { MapsViewComponent } from 'src/app/maps-view/maps-view.component'
import { BackgroundMap } from 'src/app/shared/model/background-map'

export type ProjectionTest = { code: string; projection: string; geofix: string }

export const tests: ProjectionTest[] = [
  { code: 'CRS84', projection: 'https://www.opengis.net/def/crs/OGC/1.3/CRS84', geofix: 'amsterdam-wgs84.json' },
  { code: 'EPSG:4258', projection: 'http://www.opengis.net/def/crs/EPSG/0/4258', geofix: 'amsterdam-epsg4258.json' },
  { code: 'EPSG:28992', projection: 'http://www.opengis.net/def/crs/EPSG/0/28992', geofix: 'amsterdam-epgs28992.json' },
  { code: 'EPSG:3035', projection: 'http://www.opengis.net/def/crs/EPSG/0/3035', geofix: 'amsterdam-epgs3035.json' },
]

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const getTestTitle = (test: Mocha.Suite = (Cypress as any).mocha.getRunner().suite.ctx.test): string =>
  test.parent?.title ? `${getTestTitle(test.parent)} -- ${test.title}` : test.title
export function intercept(geofix: string, realmaps: boolean = Cypress.expose('realmaps'), url: string = 'https://test/items*') {
  cy.viewport(550, 750)
  cy.intercept('GET', url, { fixture: geofix }).as('geo')

  if (realmaps) {
    cy.log('realmaps')
    cy.intercept('GET', '*grijs*').as('BRTbackground')
    cy.intercept('GET', 'https://tile.openstreetmap.org/*/*/*.png').as('OSMbackground')
  } else {
    cy.log('stubs maps')
    cy.intercept('GET', '*grijs*', { fixture: 'backgroundstub.png' }).as('BRTbackground')
    cy.intercept('GET', 'https://tile.openstreetmap.org/*/*/*.png', { fixture: '172300.png' }).as('OSMbackground')
  }
}

interface Prop {
  [key: string]: string | number | string[]
}

export function mountFeatureComponent(
  aprojection: string,
  abackground: 'OSM' | 'BRT' | undefined = 'OSM',
  amode: 'auto' | 'default' | undefined = 'default',
  acrsMap: string = '{}',
  aprop: Prop = { itemUrls: ['https://test/items'] }
) {
  const prop: Prop = {
    box: createOutputSpy('boxSpy'),
    backgroundMap: abackground,
    projection: aprojection,
    mode: amode,
    crsMap: acrsMap,
  }

  const allprop = { ...prop, ...aprop }
  cy.log(JSON.stringify(allprop))

  let mountResponse: MountResponse<FeatureViewComponent>
  cy.mount(FeatureViewComponent, {
    providers: [provideHttpClient(), FeatureService],
    imports: [
      LoggerModule.forRoot({
        level: NgxLoggerLevel.DEBUG,
      }),
    ],
    componentProperties: allprop,
  }).then(comp1 => {
    mountResponse = comp1
    const map = comp1.component.map as unknown as OLMap
    map.addEventListener('loadend', cy.stub().as('MapLoaded'))

    const viewport = map.getViewport()
    const position = viewport.getBoundingClientRect()
    cy.log(`left: ${position.left}, top: ${position.top}, width: ${position.width}, height: ${position.height}`)
    cy.log(JSON.stringify(comp1.component.itemUrls))
  })

  cy.wait('@geo')
  cy.get('@MapLoaded').should('have.been.calledOnce')
  // MountResponse needed for swapping crs's
  return cy.then(() => mountResponse)
}

export function mountMapsComponent(acrs: string, amapUrl: string, abbox: string, transparent = true, backgroundMap: BackgroundMap = 'OSM') {
  cy.viewport(550, 750)
  cy.intercept('GET', 'https://tile.openstreetmap.org/*/*/*.png', {
    fixture: '172300.png',
    headers: { 'cache-control': 'no-store' },
  }).as('OSMbackground')
  cy.intercept('GET', '*grijs*', { fixture: 'backgroundstub.png', headers: { 'cache-control': 'no-store' } }).as('BRTbackground')
  cy.intercept('GET', `${amapUrl}*`, { fixture: 'backgroundstub.png', headers: { 'cache-control': 'no-store' } }).as('map')

  return cy
    .mount(MapsViewComponent, {
      imports: [
        LoggerModule.forRoot({
          level: NgxLoggerLevel.DEBUG,
        }),
      ],
      componentProperties: { mapUrl: amapUrl, crs: acrs, bbox: abbox, transparent, backgroundMap },
    })
    .then(response => {
      response.component.map.once('loadend', cy.stub().as('MapLoaded'))
      return response
    })
}

export function idle() {
  if (Cypress.expose('networkIdle')) {
    cy.waitForNetworkIdle('*', '*', Cypress.expose('networkIdle'))
  }
}
export function screenshot(aname: string = '') {
  Cypress.Screenshot.defaults({
    overwrite: true,
  })
  cy.screenshot(aname)
}

export function zoomout(aname: string) {
  Cypress._.times(30, i => {
    cy.get('.ol-zoom-out').click()
    idle()
    cy.screenshot(getTestTitle() + aname + '_zoomout_' + i)
  })

  cy.screenshot('zoomout_final/' + aname)
}

export function downloadPng(selector: string, filename: string) {
  expect(filename).to.be.a('string')
  expect(selector).to.be.a('string')
  const path = Cypress.config('screenshotsFolder') + '/' + filename
  return cy.get(selector).then(canvas => {
    const url = (canvas[0] as HTMLCanvasElement).toDataURL()
    const data = url.replace(/^data:image\/png;base64,/, '')
    cy.writeFile(path, data, 'base64')
    cy.wrap(path)
  })
}

export function injectAxe() {
  cy.readFile('node_modules/axe-core/axe.min.js').then(source => {
    return cy.window({ log: false }).then(window => {
      window.eval(source)
    })
  })
}

function checkA11y(selector: string, skipFailures = false) {
  cy.window({ log: false })
    .then(win => (win as unknown as { axe: { run: (context: string) => Promise<AxeResults> } }).axe.run(selector))
    .then(({ violations }: AxeResults) => {
      violations.forEach((v: Result) => {
        const targets = v.nodes.flatMap(node => node.target).join(', ')
        Cypress.log({
          $el: Cypress.$(targets),
          name: 'a11y error',
          consoleProps: () => v,
          message: `${v.id} on ${v.nodes.length} Node${v.nodes.length === 1 ? '' : 's'}`,
        })
      })
      const summary = `${violations.length} accessibility violation${violations.length === 1 ? ' was' : 's were'} detected`
      if (!skipFailures) {
        assert.equal(violations.length, 0, summary)
      } else if (violations.length) {
        Cypress.log({ name: 'a11y violation summary', message: summary })
      }
    })
}

export function checkAccessibility(selector: string) {
  cy.get(selector).should('be.visible')
  checkA11y(selector)
}

export function logAccessibility(selector: string) {
  cy.log('Todo: fix or change to checkAccessibility()')
  cy.get(selector)
    .should('be.visible')
    .then($el => {
      const el = $el.get(0) //native DOM element
      cy.log(el.innerHTML)
    })
  checkA11y(selector, true)
}
