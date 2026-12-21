import { userAvatarGradient, userInitial } from './avatar'

const tailwindV2ThemeColorClass =
  /^(?:from|to)-(?:gray|red|yellow|green|blue|indigo|purple|pink)-(?:400|500|600|700)$/

test.each('abcdefghz'.split(''))(
  'uses Tailwind v2 theme color classes for initial %s',
  letter => {
    const classes = userAvatarGradient(letter).split(' ')
    expect(classes).toHaveLength(2)
    for (const className of classes) {
      expect(className).toMatch(tailwindV2ThemeColorClass)
    }
  }
)

test('derives the avatar initial from the username', () => {
  expect(userInitial(' dima ')).toBe('D')
  expect(userInitial('Анна')).toBe('А')
  expect(userInitial('')).toBe('?')
})
