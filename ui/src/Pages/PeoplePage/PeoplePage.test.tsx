import React from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import {
  PeoplePage,
  FaceDetails,
  FaceGroup,
  MY_FACES_QUERY,
  HIDDEN_FACES_QUERY,
  SET_GROUP_LABEL_MUTATION,
  SET_GROUP_HIDDEN_MUTATION,
  RECOGNIZE_UNLABELED_FACES_MUTATION,
} from './PeoplePage'
import { MockedProvider } from '@apollo/client/testing'
import { MemoryRouter } from 'react-router'
import { myFaces_myFaceGroups } from './__generated__/myFaces'
import { settingsButtonClass } from '../SettingsPage/SettingsPanel'

let mockIsAdmin = true

vi.mock('../../components/routes/AuthorizedRoute', () => ({
  useIsAdmin: () => mockIsAdmin,
  Authorized: ({ children }: { children: React.ReactNode }) => children,
}))

vi.mock('../../hooks/useScrollPagination')

beforeEach(() => {
  mockIsAdmin = true
})

describe('PeoplePage component', () => {
  const graphqlMocks = [
    {
      request: {
        query: MY_FACES_QUERY,
        variables: {
          limit: 50,
          offset: 0,
        },
      },
      result: {
        data: {
          myFaceGroups: [
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '3',
              label: 'Person A',
              imageFaceCount: 2,
              imageFaces: [
                {
                  __typename: 'ImageFace',
                  id: '3',
                  rectangle: {
                    __typename: 'FaceRectangle',
                    minX: 0.2705079913139343,
                    maxX: 0.3408200144767761,
                    minY: 0.7691109776496887,
                    maxY: 0.881434977054596,
                  },
                  media: {
                    __typename: 'Media',
                    id: '63',
                    title: 'image.jpg',
                    thumbnail: {
                      __typename: 'MediaURL',
                      url: '/photo/thumbnail_image_jpg_p9x8dLWr.jpg',
                      width: 1024,
                      height: 641,
                    },
                  },
                },
              ],
            },
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '1',
              label: 'Person B',
              imageFaceCount: 1,
              imageFaces: [],
            },
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '4',
              label: null,
              imageFaceCount: 1,
              imageFaces: [],
            },
          ],
        },
      },
    },
    {
      request: {
        query: HIDDEN_FACES_QUERY,
        variables: {
          limit: 50,
          offset: 0,
        },
      },
      result: {
        data: {
          myHiddenFaceGroups: [],
        },
      },
    },
  ]

  test('people page', async () => {
    render(
      <MemoryRouter initialEntries={['/people']}>
        <MockedProvider mocks={graphqlMocks} addTypename={false}>
          <PeoplePage />
        </MockedProvider>
      </MemoryRouter>
    )

    expect(screen.getByTestId('Layout')).toBeInTheDocument()
    expect(screen.getByText('Recognize unlabeled faces')).toBeInTheDocument()

    expect(
      screen.getByRole('button', { name: /Recognize unlabeled faces/i })
    ).toHaveClass(...settingsButtonClass('primary', 'md').split(' '))
    expect(screen.getByRole('button', { name: /Merge/i })).toHaveClass(
      ...settingsButtonClass('ghost', 'md').split(' ')
    )

    await waitFor(() => {
      expect(screen.getByText('Person A')).toBeInTheDocument()
      expect(screen.getByText('Person B')).toBeInTheDocument()
    })

    expect(
      screen
        .getAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/1')
    ).toBeTruthy()

    expect(
      screen
        .getAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/3')
    ).toBeTruthy()

    const namedLink = screen
      .getAllByRole('link')
      .find(x => x.getAttribute('href') == '/people/3')
    expect(namedLink).toBeTruthy()
    expect(namedLink?.parentElement).toHaveClass('w-[174px]')
    expect(namedLink?.parentElement).not.toHaveClass(
      'rounded-2xl',
      'border',
      'bg-white',
      'p-3',
      'shadow-sm'
    )
    expect(
      screen.queryByRole('button', { name: 'Hide' })
    ).not.toBeInTheDocument()

    expect(
      screen
        .queryAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/4')
    ).toBeFalsy()

    fireEvent.click(screen.getByRole('button', { name: /^Unlabeled\s+\d+$/i }))

    const unlabeledLink = screen
      .getAllByRole('link')
      .find(x => x.getAttribute('href') == '/people/4')
    expect(unlabeledLink).toBeTruthy()
    expect(unlabeledLink?.parentElement).toHaveClass(
      'rounded-2xl',
      'border',
      'bg-white',
      'p-3',
      'shadow-sm'
    )

    const hideButton = screen.getByRole('button', { name: 'Hide' })
    expect(hideButton).toHaveClass(
      ...settingsButtonClass('subtle', 'sm').split(' ')
    )
    expect(unlabeledLink?.parentElement).toContainElement(hideButton)
    expect(
      screen.queryByRole('button', { name: /Hidden/i })
    ).not.toBeInTheDocument()
  })

  test('recognizes unlabeled faces with progress, result count and refresh', async () => {
    const recognizeMutation = {
      request: {
        query: RECOGNIZE_UNLABELED_FACES_MUTATION,
      },
      delay: 50,
      result: {
        data: {
          recognizeUnlabeledFaces: [
            { __typename: 'ImageFace', id: '11' },
            { __typename: 'ImageFace', id: '12' },
          ],
        },
      },
    }
    const refreshedFaces = {
      request: {
        query: MY_FACES_QUERY,
        variables: {
          limit: 50,
          offset: 0,
        },
      },
      result: {
        data: {
          myFaceGroups: [
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '3',
              label: 'Person Updated',
              imageFaceCount: 3,
              imageFaces: [],
            },
          ],
        },
      },
    }

    render(
      <MemoryRouter initialEntries={['/people']}>
        <MockedProvider
          mocks={[...graphqlMocks, recognizeMutation, refreshedFaces]}
          addTypename={false}
        >
          <PeoplePage />
        </MockedProvider>
      </MemoryRouter>
    )

    await waitFor(() => {
      expect(screen.getByText('Person A')).toBeInTheDocument()
    })

    fireEvent.click(
      screen.getByRole('button', { name: /Recognize unlabeled faces/i })
    )

    expect(screen.getByRole('button', { name: /Recognizing/i })).toBeDisabled()

    expect(await screen.findByText('Recognized faces: 2')).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByText('Person Updated')).toBeInTheDocument()
    })
  })

  test('shows an error when unlabeled faces recognition fails', async () => {
    const recognizeMutation = {
      request: {
        query: RECOGNIZE_UNLABELED_FACES_MUTATION,
      },
      error: new Error('boom'),
    }

    render(
      <MemoryRouter initialEntries={['/people']}>
        <MockedProvider
          mocks={[...graphqlMocks, recognizeMutation]}
          addTypename={false}
        >
          <PeoplePage />
        </MockedProvider>
      </MemoryRouter>
    )

    await waitFor(() => {
      expect(screen.getByText('Person A')).toBeInTheDocument()
    })

    fireEvent.click(
      screen.getByRole('button', { name: /Recognize unlabeled faces/i })
    )

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not recognize unlabeled faces. Please try again.'
    )
    expect(
      screen.getByRole('button', { name: /Recognize unlabeled faces/i })
    ).toBeEnabled()
  })

  test('shows hidden groups collapsed and restores them', async () => {
    const hiddenGroup = {
      __typename: 'FaceGroup',
      avatarImageFace: null,
      id: '9',
      label: null,
      imageFaceCount: 1,
      imageFaces: [],
    }
    const visibleQueryResult = {
      request: {
        query: MY_FACES_QUERY,
        variables: { limit: 50, offset: 0 },
      },
      result: {
        data: {
          myFaceGroups: [
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '1',
              label: 'Person B',
              imageFaceCount: 1,
              imageFaces: [],
            },
          ],
        },
      },
    }
    const hiddenQueryResult = {
      request: {
        query: HIDDEN_FACES_QUERY,
        variables: { limit: 50, offset: 0 },
      },
      result: {
        data: {
          myHiddenFaceGroups: [hiddenGroup],
        },
      },
    }
    const restoreMutation = {
      request: {
        query: SET_GROUP_HIDDEN_MUTATION,
        variables: {
          groupID: '9',
          hidden: false,
        },
      },
      newData: vi.fn(() => ({
        data: {
          setFaceGroupHidden: {
            __typename: 'FaceGroup',
            avatarImageFace: null,
            id: '9',
            label: null,
            hidden: false,
          },
        },
      })),
    }

    render(
      <MemoryRouter initialEntries={['/people']}>
        <MockedProvider
          mocks={[
            visibleQueryResult,
            hiddenQueryResult,
            restoreMutation,
            visibleQueryResult,
            hiddenQueryResult,
          ]}
          addTypename={false}
        >
          <PeoplePage />
        </MockedProvider>
      </MemoryRouter>
    )

    await waitFor(() => {
      expect(screen.getByText('Person B')).toBeInTheDocument()
      expect(
        screen.getByRole('button', { name: /Hidden/i })
      ).toBeInTheDocument()
    })

    expect(
      screen
        .queryAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/9')
    ).toBeFalsy()

    fireEvent.click(screen.getByRole('button', { name: /Hidden/i }))

    expect(
      screen
        .getAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/9')
    ).toBeTruthy()

    expect(screen.getByRole('button', { name: 'Restore' })).toHaveClass(
      ...settingsButtonClass('subtle', 'sm').split(' ')
    )

    fireEvent.click(screen.getByRole('button', { name: 'Restore' }))

    await waitFor(() => {
      expect(restoreMutation.newData).toHaveBeenCalled()
    })
  })

  test('shows hidden confirmation and opens hidden section after hiding a person', async () => {
    const hiddenGroup = {
      __typename: 'FaceGroup',
      avatarImageFace: null,
      id: '9',
      label: null,
      imageFaceCount: 1,
      imageFaces: [],
    }
    const visibleQueryResult = {
      request: {
        query: MY_FACES_QUERY,
        variables: { limit: 50, offset: 0 },
      },
      result: {
        data: {
          myFaceGroups: [
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '1',
              label: 'Person B',
              imageFaceCount: 1,
              imageFaces: [],
            },
          ],
        },
      },
    }
    const hiddenQueryResult = {
      request: {
        query: HIDDEN_FACES_QUERY,
        variables: { limit: 50, offset: 0 },
      },
      result: {
        data: {
          myHiddenFaceGroups: [hiddenGroup],
        },
      },
    }

    render(
      <MemoryRouter
        initialEntries={[
          {
            pathname: '/people',
            state: { hiddenGroupID: '9' },
          },
        ]}
      >
        <MockedProvider
          mocks={[visibleQueryResult, hiddenQueryResult]}
          addTypename={false}
        >
          <PeoplePage />
        </MockedProvider>
      </MemoryRouter>
    )

    await waitFor(() => {
      expect(screen.getByText('Person B')).toBeInTheDocument()
      expect(screen.getByRole('status')).toHaveTextContent(
        'Person hidden. You can restore them in the Hidden section.'
      )
      expect(screen.getByRole('button', { name: /Hidden/i })).toHaveAttribute(
        'aria-expanded',
        'true'
      )
    })
    expect(
      screen
        .getAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/9')
    ).toBeTruthy()
  })

  test('hides management controls and unlabeled or hidden people from non-admin users', async () => {
    mockIsAdmin = false
    const hiddenMock = {
      request: {
        query: HIDDEN_FACES_QUERY,
        variables: {
          limit: 50,
          offset: 0,
        },
      },
      result: {
        data: {
          myHiddenFaceGroups: [
            {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '9',
              label: 'Hidden Person',
              imageFaceCount: 1,
              imageFaces: [],
            },
          ],
        },
      },
    }

    render(
      <MemoryRouter initialEntries={['/people']}>
        <MockedProvider
          mocks={[graphqlMocks[0], hiddenMock]}
          addTypename={false}
        >
          <PeoplePage />
        </MockedProvider>
      </MemoryRouter>
    )

    await waitFor(() => {
      expect(screen.getByText('Person A')).toBeInTheDocument()
      expect(screen.getByText('Person B')).toBeInTheDocument()
    })

    expect(
      screen.queryByRole('button', { name: /Recognize unlabeled faces/i })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /Merge/i })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Hide' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Unlabeled')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /Hidden/i })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Hidden Person')).not.toBeInTheDocument()
    expect(
      screen
        .queryAllByRole('link')
        .some(x => x.getAttribute('href') == '/people/4')
    ).toBeFalsy()

    fireEvent.click(screen.getByText('Person A'))
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })
})

describe('FaceGroup component', () => {
  test('uses the selected avatar face for the preview', () => {
    const group: myFaces_myFaceGroups = {
      __typename: 'FaceGroup',
      id: '3',
      label: 'Person A',
      imageFaceCount: 2,
      avatarImageFace: {
        __typename: 'ImageFace',
        id: '4',
        rectangle: {
          __typename: 'FaceRectangle',
          minX: 0.1,
          maxX: 0.2,
          minY: 0.1,
          maxY: 0.2,
        },
        media: {
          __typename: 'Media',
          id: '64',
          title: 'avatar.jpg',
          thumbnail: {
            __typename: 'MediaURL',
            url: '/photo/avatar.jpg',
            width: 200,
            height: 200,
          },
        },
      },
      imageFaces: [
        {
          __typename: 'ImageFace',
          id: '5',
          rectangle: {
            __typename: 'FaceRectangle',
            minX: 0.3,
            maxX: 0.4,
            minY: 0.3,
            maxY: 0.4,
          },
          media: {
            __typename: 'Media',
            id: '65',
            title: 'fallback.jpg',
            thumbnail: {
              __typename: 'MediaURL',
              url: '/photo/fallback.jpg',
              width: 200,
              height: 200,
            },
          },
        },
      ],
    }

    render(
      <MemoryRouter>
        <MockedProvider mocks={[]} addTypename={false}>
          <FaceGroup group={group} />
        </MockedProvider>
      </MemoryRouter>
    )

    expect(screen.getByRole('img')).toHaveAttribute(
      'src',
      'http://localhost:3000/photo/avatar.jpg'
    )
  })

  test('renders named people without card chrome or hide action', () => {
    const group: myFaces_myFaceGroups = {
      __typename: 'FaceGroup',
      id: '3',
      label: 'Person A',
      imageFaceCount: 2,
      avatarImageFace: null,
      imageFaces: [],
    }

    render(
      <MemoryRouter>
        <MockedProvider mocks={[]} addTypename={false}>
          <FaceGroup group={group} canEdit frameless />
        </MockedProvider>
      </MemoryRouter>
    )

    const card = screen.getByRole('link').parentElement
    expect(card).toHaveClass('w-[174px]')
    expect(card).not.toHaveClass(
      'rounded-2xl',
      'border',
      'bg-white',
      'p-3',
      'shadow-sm'
    )
    expect(
      screen.queryByRole('button', { name: 'Hide' })
    ).not.toBeInTheDocument()
  })
})

describe('FaceDetails component', () => {
  const faceGroup: myFaces_myFaceGroups = {
    id: '3',
    label: null,
    imageFaceCount: 2,
    avatarImageFace: null,
    imageFaces: [
      {
        id: '3',
        rectangle: {
          minX: 0.2705079913139343,
          maxX: 0.3408200144767761,
          minY: 0.7691109776496887,
          maxY: 0.881434977054596,
          __typename: 'FaceRectangle',
        },
        media: {
          id: '63',
          title: 'image.jpg',
          thumbnail: {
            url: '/photo/thumbnail_image_jpg_p9x8dLWr.jpg',
            width: 1024,
            height: 641,
            __typename: 'MediaURL',
          },
          __typename: 'Media',
        },
        __typename: 'ImageFace',
      },
    ],
    __typename: 'FaceGroup',
    avatarImageFace: null,
  }

  test('unlabeled, no images', () => {
    const emptyFaceGroup: myFaces_myFaceGroups = {
      ...faceGroup,
      imageFaces: [],
    }

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <FaceDetails
          editLabel={false}
          setEditLabel={vi.fn()}
          group={emptyFaceGroup}
        />
      </MockedProvider>
    )

    expect(screen.getByText('Unlabeled')).toBeInTheDocument()
  })

  test('labeled, with thumbnail', () => {
    const labeledFaceGroup: myFaces_myFaceGroups = {
      ...faceGroup,
      label: 'Some label',
    }

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <FaceDetails
          editLabel={false}
          setEditLabel={vi.fn()}
          group={labeledFaceGroup}
        />
      </MockedProvider>
    )

    expect(screen.getByText(labeledFaceGroup.label!)).toBeInTheDocument()
    expect(screen.queryByText('Unlabeled')).not.toBeInTheDocument()
  })

  test('does not allow editing labels without management permission', () => {
    const labeledFaceGroup: myFaces_myFaceGroups = {
      ...faceGroup,
      label: 'Some label',
    }

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <FaceDetails
          canEdit={false}
          editLabel={false}
          setEditLabel={vi.fn()}
          group={labeledFaceGroup}
        />
      </MockedProvider>
    )

    expect(screen.getByText(labeledFaceGroup.label!)).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()

    fireEvent.click(screen.getByText(labeledFaceGroup.label!))
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })

  test('add label to face group', async () => {
    const graphqlMocks = [
      {
        request: {
          query: SET_GROUP_LABEL_MUTATION,
          variables: {
            groupID: '3',
            label: 'John Doe',
          },
        },
        newData: vi.fn(() => ({
          data: {
            setFaceGroupLabel: {
              __typename: 'FaceGroup',
              avatarImageFace: null,
              id: '3',
              label: 'John Doe',
            },
          },
        })),
      },
    ]
    render(
      <MockedProvider mocks={graphqlMocks} addTypename={false}>
        <MemoryRouter>
          <FaceGroup group={faceGroup} canEdit />
        </MemoryRouter>
      </MockedProvider>
    )

    const btn = screen.getByRole('button', { name: 'Unlabeled' })
    expect(btn).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()

    fireEvent.click(btn)

    const input = screen.getByRole('textbox')
    expect(input).toBeInTheDocument()
    expect(input).toHaveValue('')

    fireEvent.change(input, { target: { value: 'John Doe' } })
    fireEvent.keyUp(input, { key: 'Enter', code: 'Enter' })

    await waitFor(() => {
      expect(graphqlMocks[0].newData).toHaveBeenCalled()
    })
  })

  test('hide face group', async () => {
    const hideMutation = {
      request: {
        query: SET_GROUP_HIDDEN_MUTATION,
        variables: {
          groupID: '3',
          hidden: true,
        },
      },
      newData: vi.fn(() => ({
        data: {
          setFaceGroupHidden: {
            __typename: 'FaceGroup',
            avatarImageFace: null,
            id: '3',
            label: null,
            hidden: true,
          },
        },
      })),
    }
    render(
      <MockedProvider mocks={[hideMutation]} addTypename={false}>
        <MemoryRouter>
          <FaceGroup group={faceGroup} canHide />
        </MemoryRouter>
      </MockedProvider>
    )

    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))

    expect(screen.getByRole('button', { name: 'Hide' })).toHaveClass(
      ...settingsButtonClass('subtle', 'sm').split(' ')
    )

    await waitFor(() => {
      expect(hideMutation.newData).toHaveBeenCalled()
    })
  })

  test('cancel add label to face group', () => {
    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <MemoryRouter>
          <FaceGroup group={faceGroup} canEdit />
        </MemoryRouter>
      </MockedProvider>
    )

    const btn = screen.getByRole('button', { name: 'Unlabeled' })
    expect(btn).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
    expect(screen.queryByText('Unlabeled')).toBeInTheDocument()

    fireEvent.click(btn)

    const input = screen.getByRole('textbox')
    expect(input).toBeInTheDocument()
    expect(input).toHaveValue('')

    fireEvent.change(input, { target: { value: 'John Doe' } })
    fireEvent.keyDown(input, { key: 'Escape', code: 'Escape' })

    expect(screen.queryByText('Unlabeled')).toBeInTheDocument()
  })
})
