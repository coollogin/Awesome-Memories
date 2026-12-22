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
    querySourceFeatures: vi.fn(() => []),
  } as unknown as mapboxgl.Map
  const mapboxLibrary = {
    NavigationControl: class {},
  } as unknown as typeof mapboxgl

  configureMapbox({
    mapboxData: undefined,
    dispatchMarkerMedia: vi.fn(),
  })(map, mapboxLibrary)
  handlers.load()

  expect(addSource).toHaveBeenCalledWith(
    'media',
    expect.objectContaining({
      type: 'geojson',
      cluster: true,
      clusterRadius: 50,
      maxzoom: 22,
      clusterMaxZoom: 22,
    })
  )
})
