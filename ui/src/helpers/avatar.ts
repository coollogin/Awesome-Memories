const avatarColors: Record<string, string> = {
  a: 'from-blue-500 to-indigo-500',
  b: 'from-indigo-500 to-purple-500',
  c: 'from-purple-500 to-pink-500',
  d: 'from-blue-400 to-blue-600',
  e: 'from-green-500 to-green-700',
  f: 'from-blue-500 to-purple-500',
  g: 'from-yellow-500 to-red-500',
  h: 'from-red-500 to-pink-500',
}

export const userAvatarGradient = (username: string) => {
  const first = Array.from(username.trim())[0]?.toLowerCase() ?? ''
  return avatarColors[first] ?? 'from-blue-500 to-indigo-500'
}

export const userInitial = (username: string) =>
  Array.from(username.trim())[0]?.toUpperCase() ?? '?'
