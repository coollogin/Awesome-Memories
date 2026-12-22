import type mapboxgl from 'mapbox-gl'
import { act, waitFor } from '@testing-library/react'
import { registerMediaMarkers } from './mapboxHelperFunctions'
import type { MediaMarker } from '../../Pages/PlacesPage/MapPresentMarker'

type FakeMarker = {
  element: HTMLElement
  addTo: ReturnType<typeof vi.fn>
  remove: ReturnType<typeof vi.fn>
  setLngLat: ReturnType<typeof vi.fn>
  getElement: () => HTMLElement
}

const createMapboxLibrary = () => {
  const markers: FakeMarker[] = []

  class Marker {
    element: HTMLElement
    addTo = vi.fn(() => this)
    remove = vi.fn(() => this)
    setLngLat = vi.fn(() => this)
    getElement = () => this.element

    constructor({ element }: { element: HTMLElement }) {
      this.element = element
      markers.push(this as unknown as FakeMarker)
    }
  }

  return {
    mapboxLibrary: { Marker } as unknown as typeof mapboxgl,
    markers,
  }
}

const createMap = (getFeatures: () => unknown[]) => {
  const handlers: Record<string, Array<() => void>> = {}
  const isSourceLoaded = vi.fn(() => true)

  const map = {
    on: vi.fn((event: string, handler: () => void) => {
      handlers[event] = [...(handlers[event] ?? []), handler]
    }),
    off: vi.fn(),
    querySourceFeatures: vi.fn(() => getFeatures()),
    getSource: vi.fn(() => ({})),
    isSourceLoaded,
  } as unknown as mapboxgl.Map

  return {
    map,
    isSourceLoaded,
    trigger: (event: string) => {
      handlers[event]?.forEach(handler => handler())
    },
  }
}

const clusterFeature = (count: number, coordinates: [number, number]) => ({
  type: 'Feature',
  geometry: {
    type: 'Point',
    coordinates,
  },
  properties: {
    id: 1,
    cluster: true,
    cluster_id: '1',
    point_count_abbreviated: count,
    media_id: '1',
    thumbnail: JSON.stringify({ url: 'thumb.jpg' }),
  },
})

test('adds a fresh marker on each registered map', () => {
  const { mapboxLibrary, markers } = createMapboxLibrary()
  const first = createMap(() => [clusterFeature(3, [1, 2])])
  const second = createMap(() => [clusterFeature(3, [1, 2])])

  act(() => {
    registerMediaMarkers({
      map: first.map,
      mapboxLibrary,
      dispatchMarkerMedia: vi.fn(),
    })
    registerMediaMarkers({
      map: second.map,
      mapboxLibrary,
      dispatchMarkerMedia: vi.fn(),
    })
  })

  expect(markers).toHaveLength(2)
  expect(markers[1].addTo).toHaveBeenCalledWith(second.map)
})

test('updates an existing cluster marker when its data changes', async () => {
  const { mapboxLibrary, markers } = createMapboxLibrary()
  let feature = clusterFeature(3, [1, 2]) as {
    geometry: { coordinates: [number, number] }
    properties: MediaMarker
  }
  const { map, trigger } = createMap(() => [feature])

  act(() => {
    registerMediaMarkers({
      map,
      mapboxLibrary,
      dispatchMarkerMedia: vi.fn(),
    })
  })
  await waitFor(() => {
    expect(markers[0].element.textContent).toContain('3')
  })

  feature = clusterFeature(5, [10, 20]) as typeof feature
  act(() => {
    trigger('sourcedata')
  })

  expect(markers).toHaveLength(1)
  expect(markers[0].setLngLat).toHaveBeenLastCalledWith([10, 20])
  await waitFor(() => {
    expect(markers[0].element.textContent).toContain('5')
  })
})

test('keeps existing markers while the media source is reloading', () => {
  const { mapboxLibrary, markers } = createMapboxLibrary()
  let sourceLoaded = true
  let features: unknown[] = [clusterFeature(3, [1, 2])]
  const { map, isSourceLoaded, trigger } = createMap(() =>
    sourceLoaded ? features : []
  )
  isSourceLoaded.mockImplementation(() => sourceLoaded)

  act(() => {
    registerMediaMarkers({
      map,
      mapboxLibrary,
      dispatchMarkerMedia: vi.fn(),
    })
  })

  sourceLoaded = false
  features = []
  act(() => {
    trigger('sourcedata')
  })

  expect(markers[0].remove).not.toHaveBeenCalled()
})
