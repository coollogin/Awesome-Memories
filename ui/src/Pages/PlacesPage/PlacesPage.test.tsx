import type mapboxgl from 'mapbox-gl'
import { configureMapbox } from './PlacesPage'

test('keeps media with identical coordinates clustered at maximum zoom', () => {
  const handlers: Record<string, () => void> = {}
  const addSource = vi.fn()
  const map = {
    addControl: vi.fn(),
    addLayer: vi.fn(),
    addSource,
    on: (event: string, handler: () => void) => {
      handlers[event] = handler
    },
    off: vi.fn(),
    getSource: vi.fn(() => ({})),
    isSourceLoaded: vi.fn(() => true),
    querySourceFeatures: vi.fn(() => []),
  } as unknown as mapboxgl.Map
  const mapboxLibrary = {
    NavigationControl: class {},
  } as unknown as typeof mapboxgl
  const geoJson = JSON.stringify({
    type: 'FeatureCollection',
    features: [],
  })

  configureMapbox({
    dispatchMarkerMedia: vi.fn(),
  })(map, mapboxLibrary, {
    mapboxToken: 'pk.test',
    myMediaGeoJson: geoJson as unknown as object,
  })
  handlers.load()

  expect(addSource).toHaveBeenCalledWith(
    'media',
    expect.objectContaining({
      type: 'geojson',
      data: geoJson,
      cluster: true,
      clusterRadius: 50,
      maxzoom: 22,
      clusterMaxZoom: 22,
    })
  )
})
