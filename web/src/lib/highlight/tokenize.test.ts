import { describe, expect, it } from 'vite-plus/test'
import { languageOf, tokenize, type Language } from './tokenize'

const kinds = (lang: Language, line: string): [string, string | undefined][] =>
  tokenize(lang, line).map((t) => [t.text, t.kind])

describe('languageOf', () => {
  it('reads the language from the extension or the file name', () => {
    const cases: Record<string, string | null> = {
      'internal/github/prs.go': 'go',
      'web/src/App.tsx': 'ts',
      'a.mjs': 'js',
      '.github/workflows/ci.yml': 'yaml',
      'package.json': 'json',
      'tool.py': 'python',
      'lib.rs': 'rust',
      'Program.cs': 'csharp',
      'Main.java': 'java',
      'run.sh': 'shell',
      Dockerfile: 'docker',
      'deploy/Dockerfile.prod': 'docker',
      'README.md': 'markdown',
      'site.css': 'css',
      'index.html': 'html',
      'q.sql': 'sql',
      'photo.png': null,
      Makefile: null,
      '.env': null,
    }
    for (const [name, lang] of Object.entries(cases)) expect([name, languageOf(name)]).toEqual([name, lang])
  })

  it('does not trust a name that is an object property', () => {
    expect(languageOf('x.constructor')).toBeNull()
    expect(languageOf('__proto__')).toBeNull()
  })
})

describe('tokenize', () => {
  it('joins back into the exact line for every language', () => {
    const line = 'if (a < b && c == "x<script>") { return `t${1}` } // done 0x1F <b>&amp;</b>'
    for (const lang of [
      'go',
      'ts',
      'js',
      'python',
      'rust',
      'csharp',
      'java',
      'shell',
      'docker',
      'yaml',
      'json',
      'css',
      'html',
      'sql',
      'markdown',
    ] as const)
      expect(
        tokenize(lang, line)
          .map((t) => t.text)
          .join(''),
      ).toBe(line)
  })

  it('marks keywords, strings, numbers and trailing comments in Go', () => {
    expect(kinds('go', 'return x + 42 // note')).toEqual([
      ['return', 'keyword'],
      [' x + ', undefined],
      ['42', 'number'],
      [' ', undefined],
      ['// note', 'comment'],
    ])
    expect(kinds('go', 'name := "a\\"b"')).toContainEqual(['"a\\"b"', 'string'])
  })

  it('treats a keyword inside a string or a comment as part of it', () => {
    expect(kinds('ts', "const s = 'return'")).toContainEqual(["'return'", 'string'])
    expect(kinds('python', '# if for while')).toEqual([['# if for while', 'comment']])
  })

  it('colors the continuation lines of a block comment', () => {
    expect(kinds('ts', ' * @param x the value')).toEqual([[' * @param x the value', 'comment']])
    expect(kinds('ts', ' */')).toEqual([[' */', 'comment']])
    expect(kinds('ts', 'a * b')).toEqual([['a * b', undefined]])
  })

  it('reads yaml keys and values, and leaves a url alone', () => {
    expect(kinds('yaml', '  runs-on: ubuntu-latest # runner')).toEqual([
      ['  ', undefined],
      ['runs-on', 'type'],
      [': ubuntu-latest ', undefined],
      ['# runner', 'comment'],
    ])
    expect(kinds('yaml', 'url: http://x.y/z')[0]).toEqual(['url', 'type'])
    expect(kinds('yaml', 'url: http://x.y/z').some(([t, k]) => t.startsWith('http') && k === 'type')).toBe(
      false,
    )
  })

  it('reads json keys, strings and literals', () => {
    expect(kinds('json', '  "a": [1, true, null, "x"]')).toEqual([
      ['  ', undefined],
      ['"a"', 'type'],
      [': [', undefined],
      ['1', 'number'],
      [', ', undefined],
      ['true', 'keyword'],
      [', ', undefined],
      ['null', 'keyword'],
      [', ', undefined],
      ['"x"', 'string'],
      [']', undefined],
    ])
  })

  it('reads shell variables, dockerfile instructions, sql case-insensitively, html tags and markdown headings', () => {
    expect(kinds('shell', 'echo "$HOME"')).toContainEqual(['"$HOME"', 'string'])
    expect(kinds('shell', 'export PATH=$PATH:/x')).toContainEqual(['$PATH', 'type'])
    expect(kinds('docker', 'FROM golang:1.23 AS build')[0]).toEqual(['FROM', 'keyword'])
    expect(kinds('sql', 'Select * From t -- c')[0]).toEqual(['Select', 'keyword'])
    expect(kinds('html', '<div class="a">')[0]).toEqual(['<div', 'keyword'])
    expect(kinds('markdown', '## Title')).toEqual([['## Title', 'keyword']])
  })

  it('names PascalCase identifiers as types and leaves lower case alone', () => {
    expect(kinds('go', 'var c Client')).toContainEqual(['Client', 'type'])
    expect(kinds('go', 'client')).toEqual([['client', undefined]])
    expect(kinds('go', 'URL')).toEqual([['URL', undefined]])
  })

  it('never throws on an unterminated string, an empty line or a very long line', () => {
    expect(tokenize('ts', 'const s = "open')).toBeTruthy()
    expect(tokenize('ts', '')).toEqual([])
    const long = 'x'.repeat(5000)
    expect(tokenize('ts', long)).toEqual([{ text: long }])
  })

  it('returns hostile text as data: a script tag stays a plain string of characters', () => {
    const tokens = tokenize('html', '<script>alert(1)</script>')
    expect(tokens.map((t) => t.text).join('')).toBe('<script>alert(1)</script>')
    expect(tokens.every((t) => typeof t.text === 'string' && !('html' in t))).toBe(true)
  })
})
