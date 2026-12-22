import type mapboxgl from 'mapbox-gl'
import type geojson from 'geojson'
import React from 'react'
import { createRoot } from 'react-dom/client'
import type { Root } from 'react-dom/client'
import MapClusterMarker from '../../Pages/PlacesPage/MapClusterMarker'
import { MediaMarker } from '../../Pages/PlacesPage/MapPresentMarker'
import { PlacesAction } from '../../Pages/PlacesPage/placesReducer'

type registerMediaMarkersArgs = {
  map: mapboxgl.Map
  mapboxLibrary: typeof mapboxgl
  dispatchMarkerMedia: React.Dispatch<PlacesAction>
}

/**
 * Add appropriate event handlers to the map, to render and update media markers
 * Expects the provided mapbox map to contain geojson source of media
 */
export const registerMediaMarkers = (args: registerMediaMarkersArgs) => {
  const markers: { [key: string]: mapboxgl.Marker } = {}
  const markerRoots: { [key: string]: Root } = {}
  const markerSignatures: { [key: string]: string } = {}
  let markersOnScreen: { [key: string]: mapboxgl.Marker } = {}

  const updateMarkers = () => {
    if (
      args.map.getSource('media') == null ||
      !args.map.isSourceLoaded('media')
    ) {
      return
    }

    const newMarkers: typeof markers = {}
    const features = args.map.querySourceFeatures('media')

    // for every media on the screen, create an HTML marker for it (if we didn't yet),
    // and add it to the map if it's not there already
    for (const feature of features) {
      const point = feature.geometry as geojson.Point
      const coords = point.coordinates as [number, number]
      const props = feature.properties as MediaMarker
      if (props == null) {
        console.warn('WARN: geojson feature had no properties', feature)
        continue
      }

      const id = props.cluster
        ? `cluster_${props.cluster_id}`
        : `media_${props.media_id}`
      const signature = JSON.stringify(props)

      let marker = markers[id]
      if (!marker) {
        const el = document.createElement('div')
        const root = createRoot(el)
        markerRoots[id] = root
        renderMarkerContent(root, props, args.dispatchMarkerMedia)
        marker = markers[id] = new args.mapboxLibrary.Marker({
          element: el,
        }).setLngLat(coords)
        markerSignatures[id] = signature
      } else {
        marker.setLngLat(coords)
        if (markerSignatures[id] !== signature) {
          renderMarkerContent(markerRoots[id], props, args.dispatchMarkerMedia)
          markerSignatures[id] = signature
        }
      }
      newMarkers[id] = marker

      if (!markersOnScreen[id]) marker.addTo(args.map)
    }
    // for every marker we've added previously, remove those that are no longer visible
    for (const id in markersOnScreen) {
      if (!newMarkers[id]) markersOnScreen[id].remove()
    }
    markersOnScreen = newMarkers
  }

  args.map.on('move', updateMarkers)
  args.map.on('moveend', updateMarkers)
  args.map.on('sourcedata', updateMarkers)
  updateMarkers()

  return () => {
    args.map.off('move', updateMarkers)
    args.map.off('moveend', updateMarkers)
    args.map.off('sourcedata', updateMarkers)
    for (const id in markers) {
      markers[id].remove()
      markerRoots[id].unmount()
    }
    markersOnScreen = {}
  }
}

function renderMarkerContent(
  root: Root,
  geojsonProps: MediaMarker,
  dispatchMarkerMedia: React.Dispatch<PlacesAction>
) {
  root.render(
    <MapClusterMarker
      marker={geojsonProps}
      dispatchMarkerMedia={dispatchMarkerMedia}
    />
  )
}
