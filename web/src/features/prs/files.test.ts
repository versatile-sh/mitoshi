import { describe, expect, it } from 'vite-plus/test'
import { parsePatch } from '../../lib/diff'
import { fileTitle, filesTotals, noDiff, rowsIn, startsCollapsed, tooLong, WHOLE_ROWS } from './files'
import type { PrFile } from './types'

const file = (over: Partial<PrFile> = {}): PrFile => ({
  filename: 'a.go',
  status: 'modified',
  additions: 3,
  deletions: 1,
  changes: 4,
  patch: '@@ -1 +1 @@\n-a\n+b',
  ...over,
})

const bare = (over: Partial<PrFile> = {}): PrFile => {
  const f = file(over)
  delete f.patch
  return f
}

describe('startsCollapsed', () => {
  it('opens a short file and collapses a long one or one with no patch', () => {
    expect(startsCollapsed(file())).toBe(false)
    expect(startsCollapsed(file({ changes: 401 }))).toBe(true)
    expect(startsCollapsed(file({ patch: 'x'.repeat(40_001) }))).toBe(true)
    expect(startsCollapsed(bare())).toBe(true)
  })
})

describe('rowsIn', () => {
  it('counts the rows the diff view draws', () => {
    for (const patch of [
      '@@ -1 +1 @@\n-a\n+b',
      '@@ -1,2 +1,2 @@ func a() {\n keep\n-old\n+new\n@@ -9 +9 @@\n+@@ not a header\n\\ No newline at end of file\n',
      '',
    ]) {
      const hunks = parsePatch(patch)
      expect(rowsIn(patch)).toEqual({
        lines: hunks.reduce((n, h) => n + h.lines.length, 0),
        hunks: hunks.length,
      })
    }
  })
})

const withLines = (n: number) =>
  file({ patch: ['@@ -0,0 +1 @@', ...Array.from({ length: n }, () => '+a')].join('\n') })

describe('tooLong', () => {
  it('adds up the rows of the open files', () => {
    expect(tooLong([withLines(WHOLE_ROWS - 1)])).toBe(false)
    expect(tooLong([withLines(WHOLE_ROWS)])).toBe(true)
    expect(tooLong([withLines(WHOLE_ROWS / 2), withLines(WHOLE_ROWS / 2)])).toBe(true)
    expect(tooLong([bare(), bare()])).toBe(false)
  })
})

describe('noDiff', () => {
  it('has nothing to say about a file with patch text', () => {
    expect(noDiff(file())).toBeNull()
  })
  it('tells a binary, a rename, a file GitHub left out and one past the limit apart', () => {
    expect(noDiff(bare({ additions: 0, deletions: 0, changes: 0 }))).toBe('binary')
    expect(noDiff(bare({ additions: 0, deletions: 0, changes: 0, status: 'renamed' }))).toBe('renamed')
    expect(noDiff(bare())).toBe('oversized')
    expect(noDiff(bare({ patch_truncated: true }))).toBe('cut')
  })
})

describe('filesTotals and fileTitle', () => {
  it('sums the counts', () => {
    expect(filesTotals([file(), file({ additions: 10, deletions: 0 })])).toEqual({
      additions: 13,
      deletions: 1,
    })
  })
  it('shows the old path only for a rename', () => {
    expect(fileTitle(file({ status: 'renamed', filename: 'b.go', previous_filename: 'a.go' }))).toEqual({
      name: 'b.go',
      from: 'a.go',
    })
    expect(fileTitle(file())).toEqual({ name: 'a.go', from: null })
  })
})
