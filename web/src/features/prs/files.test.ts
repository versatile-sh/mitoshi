import { describe, expect, it } from 'vite-plus/test'
import { fileTitle, filesTotals, noDiff, startsCollapsed } from './files'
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
