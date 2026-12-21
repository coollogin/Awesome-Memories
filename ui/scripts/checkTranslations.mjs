import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const require = createRequire(import.meta.url)
const config = require('../i18next-parser.config.js')

const uiRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const translationsDir = path.join(uiRoot, 'src/extractedTranslations')
const PLURAL_SUFFIX = /_(zero|one|two|few|many|other)$/

function flatten(value, prefix = '', result = {}) {
  for (const [key, child] of Object.entries(value)) {
    const fullKey = prefix ? `${prefix}.${key}` : key
    if (child && typeof child === 'object' && !Array.isArray(child)) {
      flatten(child, fullKey, result)
    } else {
      result[fullKey] = child
    }
  }
  return result
}

function normalizeKey(key) {
  return key.replace(PLURAL_SUFFIX, '')
}

function readTranslation(locale) {
  const file = path.join(translationsDir, locale, 'translation.json')
  if (!fs.existsSync(file)) {
    return null
  }
  return flatten(JSON.parse(fs.readFileSync(file, 'utf8')))
}

const errors = []

const configuredLocales = Array.isArray(config.locales) ? config.locales : []
if (configuredLocales.length === 0) {
  errors.push('i18next-parser.config.js defines no locales')
}

if (new Set(configuredLocales).size !== configuredLocales.length) {
  errors.push('i18next-parser.config.js contains duplicate locales')
}

const localeDirs = fs
  .readdirSync(translationsDir, { withFileTypes: true })
  .filter(entry => entry.isDirectory())
  .map(entry => entry.name)
  .sort()

const missingDirs = configuredLocales.filter(
  locale => !localeDirs.includes(locale)
)
const unconfiguredDirs = localeDirs.filter(
  locale => !configuredLocales.includes(locale)
)
if (missingDirs.length > 0) {
  errors.push(
    `Configured locales without translation directory: ${missingDirs.join(', ')}`
  )
}
if (unconfiguredDirs.length > 0) {
  errors.push(
    `Translation directories missing from i18next-parser.config.js: ${unconfiguredDirs.join(', ')}`
  )
}

const english = configuredLocales.includes('en')
  ? readTranslation('en')
  : null
if (!english) {
  errors.push('English translation file is missing or en is not configured')
} else {
  const emptyEnglishKeys = Object.keys(english).filter(
    key => typeof english[key] !== 'string' || english[key].trim() === ''
  )
  if (emptyEnglishKeys.length > 0) {
    errors.push(
      `English translation has empty values for: ${emptyEnglishKeys.join(', ')}`
    )
  }

  const englishByNormalizedKey = new Map()
  for (const key of Object.keys(english)) {
    const normalized = normalizeKey(key)
    if (!englishByNormalizedKey.has(normalized)) {
      englishByNormalizedKey.set(normalized, key)
    }
  }

  for (const locale of configuredLocales) {
    if (locale === 'en') {
      continue
    }
    const translation = readTranslation(locale)
    if (!translation) {
      continue
    }
    const emptyKeys = Object.keys(translation).filter(
      key => typeof translation[key] !== 'string' || translation[key].trim() === ''
    )
    if (emptyKeys.length > 0) {
      errors.push(
        `${locale} has ${emptyKeys.length} empty translation values: ${emptyKeys.join(', ')}`
      )
    }

    const localeKeys = new Set(Object.keys(translation).map(normalizeKey))
    const missing = []
    for (const [normalized, englishKey] of englishByNormalizedKey) {
      if (!localeKeys.has(normalized)) {
        missing.push(englishKey)
      }
    }
    if (missing.length > 0) {
      errors.push(
        `${locale} is missing ${missing.length} translation keys: ${missing.join(', ')}`
      )
    }
  }
}

if (errors.length > 0) {
  console.error('Translation completeness check failed:')
  for (const error of errors) {
    console.error(`- ${error}`)
  }
  process.exit(1)
}

console.log(
  `Translation check passed: ${configuredLocales.length} locales, ${Object.keys(english).length} English keys.`
)
