import React from 'react'
import {
  ApolloClient,
  ApolloProvider,
  gql,
  InMemoryCache,
} from '@apollo/client'
import { render, waitFor } from '@testing-library/react'
import useMapboxMap from './MapboxMap'

const fakeMaps: Array<{
  resize: ReturnType<typeof vi.fn>
  remove: ReturnType<typeof vi.fn>
}> = []

vi.mock('mapbox-gl', () => {
  class Map {
    resize = vi.fn()
    remove = vi.fn()

    constructor() {
      fakeMaps.push(this)
    }
  }

  return {
    default: {
      Map,
      accessToken: '',
    },
  }
})

const MAPBOX_TOKEN_QUERY = gql`
  query mapboxToken {
    mapboxToken
    myMediaGeoJson
  }
`

test('configures the map with loaded geojson and removes it on unmount', async () => {
  const geoJson = JSON.stringify({
    type: 'FeatureCollection',
    features: [],
  })
  const configureMapbox = vi.fn()
  const client = new ApolloClient({
    cache: new InMemoryCache(),
  })
  client.writeQuery({
    query: MAPBOX_TOKEN_QUERY,
    data: {
      mapboxToken: 'pk.test',
      myMediaGeoJson: geoJson,
    },
  })

  let latest: ReturnType<typeof useMapboxMap> | undefined
  const Harness = ({ configure }: { configure: typeof configureMapbox }) => {
    latest = useMapboxMap({ configureMapbox: configure })
    return <>{latest.mapContainer}</>
  }

  const { unmount } = render(
    <ApolloProvider client={client}>
      <Harness configure={configureMapbox} />
    </ApolloProvider>
  )

  await waitFor(
    () => {
      expect(configureMapbox).toHaveBeenCalledWith(
        expect.anything(),
        expect.anything(),
        expect.objectContaining({ myMediaGeoJson: geoJson })
      )
      expect(latest?.mapboxMap).toBe(fakeMaps[0])
    },
    { timeout: 3000 }
  )

  unmount()

  expect(fakeMaps[0].remove).toHaveBeenCalled()
})
