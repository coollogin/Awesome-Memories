import React from 'react'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import SingleFaceGroup, { SINGLE_FACE_GROUP } from './SingleFaceGroup'
import { MemoryRouter } from 'react-router-dom'

vi.mock('../../../hooks/useScrollPagination')

beforeAll(() => {
  global.IntersectionObserver = class {
    private callback: IntersectionObserverCallback

    constructor(callback: IntersectionObserverCallback) {
      this.callback = callback
    }

    observe(target: Element) {
      this.callback(
        [{ isIntersecting: true, target } as IntersectionObserverEntry],
        this as unknown as IntersectionObserver
      )
    }

    unobserve() {
      return undefined
    }

    disconnect() {
      return undefined
    }
  } as unknown as typeof IntersectionObserver
})

function singleFaceGroupMocks(label: string | null) {
  return [
    {
      request: {
        query: SINGLE_FACE_GROUP,
        variables: { limit: 200, offset: 0, id: '123' },
      },
      result: {
        data: {
          faceGroup: {
            __typename: 'FaceGroup',
            id: '2',
            label,
            hidden: false,
            imageFaces: [
              {
                __typename: 'ImageFace',
                id: '1',
                rectangle: {
                  __typename: 'FaceRectangle',
                  minX: 0.4912109971046448,
                  maxX: 0.5927730202674866,
                  minY: 0.2998049855232239,
                  maxY: 0.4013670086860657,
                },
                media: {
                  __typename: 'Media',
                  id: '10',
                  type: 'Photo',
                  title: '122A2785-2.jpg',
                  blurhash: null,
                  thumbnail: {
                    __typename: 'MediaURL',
                    url: '/photo/thumbnail_122A2785-2_jpg_lFmZcaN5.jpg',
                    width: 1024,
                    height: 1024,
                  },
                  highRes: {
                    __typename: 'MediaURL',
                    url: '/photo/122A2785-2_e4nCeMHU.jpg',
                  },
                  favorite: false,
                },
              },
              {
                __typename: 'ImageFace',
                id: '2',
                rectangle: {
                  __typename: 'FaceRectangle',
                  minX: 0.265625,
                  maxX: 0.3876950144767761,
                  minY: 0.1917019933462143,
                  maxY: 0.3705289959907532,
                },
                media: {
                  __typename: 'Media',
                  id: '52',
                  type: 'Photo',
                  title: 'image.png',
                  blurhash: null,
                  thumbnail: {
                    __typename: 'MediaURL',
                    url: '/photo/thumbnail_image_png_OwTDG5fM.jpg',
                    width: 1024,
                    height: 699,
                  },
                  highRes: {
                    __typename: 'MediaURL',
                    url: '/photo/image_A2YB0x3z.png',
                  },
                  favorite: false,
                },
              },
            ],
          },
        },
      },
    },
  ]
}

test('single face group', async () => {
  render(
    <MemoryRouter initialEntries={['/person/123']}>
      <MockedProvider mocks={singleFaceGroupMocks('Face Group Name')}>
        <SingleFaceGroup faceGroupID="123" />
      </MockedProvider>
    </MemoryRouter>
  )

  await waitFor(() => {
    expect(screen.getAllByRole('img')).toHaveLength(2)
  })
})

test('shows face frames always for an unlabeled face group', async () => {
  render(
    <MemoryRouter initialEntries={['/person/123']}>
      <MockedProvider mocks={singleFaceGroupMocks(null)}>
        <SingleFaceGroup faceGroupID="123" />
      </MockedProvider>
    </MemoryRouter>
  )

  await waitFor(() => {
    expect(screen.getAllByTestId('face-rectangles-overlay')).toHaveLength(2)
  })

  const previewOverlays = screen.getAllByTestId('face-rectangles-overlay')
  expect(
    previewOverlays.map(overlay => overlay.getAttribute('viewBox'))
  ).toEqual(['0 0 1024 1024', '0 0 1024 699'])
  expect(previewOverlays[0]).toHaveAttribute(
    'preserveAspectRatio',
    'xMidYMid slice'
  )
  for (const overlay of previewOverlays) {
    expect(
      within(overlay).queryByTestId('face-rectangle-hover-target')
    ).not.toBeInTheDocument()
  }

  const previewFrame = within(previewOverlays[0]).getByTestId('face-rectangle')
  expect(previewFrame.querySelector('rect')).toBeNull()
  const previewCircle = previewFrame.querySelector('circle')
  expect(Number(previewCircle?.getAttribute('cx'))).toBeCloseTo(
    ((0.4912109971046448 + 0.5927730202674866) / 2) * 1024
  )
  expect(Number(previewCircle?.getAttribute('cy'))).toBeCloseTo(
    ((0.2998049855232239 + 0.4013670086860657) / 2) * 1024
  )
  expect(Number(previewCircle?.getAttribute('r'))).toBeCloseTo(
    ((0.5927730202674866 - 0.4912109971046448) / 2) * 1024
  )

  const firstThumbnail = screen.getByTestId(
    'photo-gallery-wrapper'
  ).firstElementChild
  expect(firstThumbnail).not.toBeNull()
  fireEvent.click(firstThumbnail!)

  await waitFor(() => {
    expect(screen.getByTestId('present-overlay')).toBeInTheDocument()
  })

  const fullscreenOverlay = within(
    screen.getByTestId('present-overlay')
  ).getByTestId('face-rectangles-overlay')
  expect(fullscreenOverlay).toHaveAttribute('viewBox', '0 0 1024 1024')
  expect(fullscreenOverlay).toHaveAttribute(
    'preserveAspectRatio',
    'xMidYMid meet'
  )
  expect(
    within(fullscreenOverlay).getAllByTestId('face-rectangle')
  ).toHaveLength(1)
})

test('reveals face frames only on face hover for a named face group', async () => {
  render(
    <MemoryRouter initialEntries={['/person/123']}>
      <MockedProvider mocks={singleFaceGroupMocks('Face Group Name')}>
        <SingleFaceGroup faceGroupID="123" />
      </MockedProvider>
    </MemoryRouter>
  )

  await waitFor(() => {
    expect(screen.getAllByTestId('face-rectangles-overlay')).toHaveLength(2)
  })

  const previewOverlays = screen.getAllByTestId('face-rectangles-overlay')
  for (const overlay of previewOverlays) {
    expect(
      within(overlay).queryByTestId('face-rectangle')
    ).not.toBeInTheDocument()
  }

  const previewHoverTarget = within(previewOverlays[0]).getByTestId(
    'face-rectangle-hover-target'
  )
  fireEvent.mouseEnter(previewHoverTarget)
  expect(
    within(previewOverlays[0]).getByTestId('face-rectangle')
  ).toBeInTheDocument()
  expect(
    within(previewOverlays[1]).queryByTestId('face-rectangle')
  ).not.toBeInTheDocument()

  fireEvent.mouseLeave(previewHoverTarget)
  expect(
    within(previewOverlays[0]).queryByTestId('face-rectangle')
  ).not.toBeInTheDocument()

  const firstThumbnail = screen.getByTestId(
    'photo-gallery-wrapper'
  ).firstElementChild
  expect(firstThumbnail).not.toBeNull()
  fireEvent.click(firstThumbnail!)

  await waitFor(() => {
    expect(screen.getByTestId('present-overlay')).toBeInTheDocument()
  })

  const fullscreenOverlay = within(
    screen.getByTestId('present-overlay')
  ).getByTestId('face-rectangles-overlay')
  expect(
    within(fullscreenOverlay).queryByTestId('face-rectangle')
  ).not.toBeInTheDocument()

  const fullscreenHoverTarget = within(fullscreenOverlay).getByTestId(
    'face-rectangle-hover-target'
  )
  fireEvent.mouseEnter(fullscreenHoverTarget)
  const fullscreenFrame =
    within(fullscreenOverlay).getByTestId('face-rectangle')
  expect(fullscreenFrame.querySelector('rect')).toBeNull()
  expect(fullscreenFrame.querySelectorAll('circle')).toHaveLength(2)
})
