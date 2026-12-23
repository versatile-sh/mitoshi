import { describe, expect, it } from 'vite-plus/test'

const sources = import.meta.glob<string>(['../../**/*.{ts,tsx}', '!../../**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

/** The files that may name the key of the configuration file: the glossary, and the words by which a search finds the page. */
const NAMES_THE_KEY = new Set(['../help/glossary.ts', '../search/places.ts', '../settings/settingIndex.ts'])

const COMMENT = /\/\*[\s\S]*?\*\//g
const TEXT = /plural\([^)]*\)|'[^'\n]*'|"[^"\n]*"|`[^`\n]*`|>[^<>{}=()?|&;]+(?=[<{])/g
const CODE = /[={};]/
const WORD = /(?<![\w./:#$-])sinks?(?![\w./:=-])/i

/** What a person reads in a file: a text has a space or begins with a capital letter, the name of a key has neither. */
const textsWith = (word: RegExp, code: string): string[] =>
  [...code.replace(COMMENT, '').matchAll(TEXT)]
    .map(([piece]) => piece.replace(/^['"`>]|['"`]$/g, '').trim())
    .map((text) => text.replace(/\$\{[^}]*\}/g, '…'))
    .filter((text) => /^[A-Z]|\s/.test(text) && !CODE.test(text) && word.test(text))

describe('the words of the app', () => {
  it('knows a text from the name of a key', () => {
    const code = [
      "const tab = 'sinks'",
      "const add = 'New sink'",
      '/** A sink. */',
      '<Cell title="Sinks">',
      '<p>\n  Open the sinks\n</p>',
      '`settings/sinks/${name} is a path`',
      "plural(sinks.length, 'sink')",
    ]
    expect(textsWith(WORD, code.join('\n'))).toEqual([
      'New sink',
      'Sinks',
      'Open the sinks',
      "plural(sinks.length, 'sink')",
    ])
  })

  it('calls the place that hears of a run a destination, as `sink` is only the name of a key', () => {
    const found = Object.entries(sources)
      .filter(([file]) => !NAMES_THE_KEY.has(file))
      .flatMap(([file, code]) => textsWith(WORD, code).map((text) => `${file}: ${text}`))
    expect(Object.keys(sources).length).toBeGreaterThan(500)
    expect(found).toEqual([])
  })
})
