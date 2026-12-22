import React, { useState, useRef, useEffect } from 'react'
import { gql, useQuery } from '@apollo/client'
import type mapboxgl from 'mapbox-gl'
import styled from 'styled-components'

import 'mapbox-gl/dist/mapbox-gl.css'
import { mapboxToken } from './__generated__/mapboxToken'
import { isDarkMode } from '../../theme'

const MAPBOX_TOKEN_QUERY = gql`
  query mapboxToken {
    mapboxToken
    myMediaGeoJson
  }
`

const MapContainer = styled.div`
  width: 100%;
  height: 100%;
`

type MapboxMapProps = {
  configureMapbox(
    map: mapboxgl.Map,
    mapboxLibrary: typeof mapboxgl,
    mapboxData: mapboxToken
  ): void | (() => void)
  mapboxOptions?: Partial<mapboxgl.MapboxOptions>
}

const useMapboxMap = ({
  configureMapbox,
  mapboxOptions = undefined,
}: MapboxMapProps) => {
  const [mapboxLibrary, setMapboxLibrary] = useState<typeof mapboxgl>()
  const [map, setMap] = useState<mapboxgl.Map | null>(null)
  const mapContainer = useRef<HTMLDivElement | null>(null)
  const mapRef = useRef<mapboxgl.Map | null>(null)
  const configureMapboxRef = useRef(configureMapbox)
  configureMapboxRef.current = configureMapbox

  const { data: mapboxData } = useQuery<mapboxToken>(MAPBOX_TOKEN_QUERY, {
    fetchPolicy: 'cache-first',
  })

  useEffect(() => {
    async function loadMapboxLibrary() {
      const mapbox = (await import('mapbox-gl')).default

      setMapboxLibrary(mapbox)
    }
    loadMapboxLibrary()
  }, [])

  useEffect(() => {
    if (
      mapboxLibrary == null ||
      mapContainer.current == null ||
      mapboxData == null ||
      mapRef.current != null
    ) {
      return
    }

    if (mapboxData.mapboxToken)
      mapboxLibrary.accessToken = mapboxData.mapboxToken

    const mapInstance = new mapboxLibrary.Map({
      container: mapContainer.current,
      style: isDarkMode()
        ? 'mapbox://styles/mapbox/dark-v10'
        : 'mapbox://styles/mapbox/streets-v11',
      ...mapboxOptions,
    })

    mapRef.current = mapInstance
    const cleanupConfigureMapbox = configureMapboxRef.current(
      mapInstance,
      mapboxLibrary,
      mapboxData
    )
    mapInstance.resize()
    setMap(mapInstance)

    return () => {
      cleanupConfigureMapbox?.()
      if (mapRef.current === mapInstance) {
        mapRef.current = null
      }
      mapInstance.remove()
    }
  }, [mapboxLibrary, mapboxData])

  return {
    mapContainer: <MapContainer ref={mapContainer}></MapContainer>,
    mapboxMap: map,
    mapboxLibrary,
    mapboxToken: mapboxData?.mapboxToken || null,
    mapboxData,
  }
}

export default useMapboxMap
