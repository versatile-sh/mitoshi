import { describe, expect, it } from 'vite-plus/test'
import {
  buildTree,
  fileAnchor,
  filterFiles,
  treeOrder,
  treeRoom,
  visibleRows,
  type TreeDir,
  type TreeNode,
} from './tree'
import type { PrFile } from './types'

const file = (filename: string, over: Partial<PrFile> = {}): PrFile => ({
  filename,
  status: 'modified',
  additions: 1,
  deletions: 1,
  changes: 2,
  ...over,
})

const dir = (node: TreeNode | undefined): TreeDir => {
  if (node?.kind !== 'dir') throw new Error(`expected a folder, got ${node?.name ?? 'nothing'}`)
  return node
}

const files = [
  file('web/src/app/main.tsx', { additions: 4, deletions: 0 }),
  file('web/src/app/route.ts', { additions: 2, deletions: 3 }),
  file('README.md'),
  file('internal/server/api.go'),
  file('web/src/ui/Icon10.tsx'),
  file('web/src/ui/Icon9.tsx'),
]

describe('buildTree', () => {
  it('lists folders before files and joins a folder chain with one way through', () => {
    const tree = buildTree(files)
    expect(tree.map((n) => n.name)).toEqual(['internal/server', 'web/src', 'README.md'])
    const web = dir(tree[1])
    expect(web.key).toBe('dir:web/src')
    expect(web.children.map((n) => n.name)).toEqual(['app', 'ui'])
  })
  it('sums the lines and files under a folder', () => {
    const app = dir(dir(buildTree(files)[1]).children[0])
    expect(app).toMatchObject({ additions: 6, deletions: 3, count: 2 })
  })
  it('sorts names with numbers in reading order', () => {
    const ui = dir(dir(buildTree(files)[1]).children[1])
    expect(ui.children.map((n) => n.name)).toEqual(['Icon9.tsx', 'Icon10.tsx'])
  })
})

const roomFor = (...names: string[]): number => treeRoom(buildTree(names.map((n) => file(n))))

describe('treeRoom', () => {
  it('is enough for the longest name with its counts', () => {
    const drawn = (25 * 7.8 + 9 * 7.2) / 16
    expect(
      treeRoom(buildTree([file('spec_cypress_unix_test.go', { additions: 1508, deletions: 261 })])),
    ).toBeGreaterThan(drawn + 5)
  })

  it('grows with the name and with the folders around it', () => {
    expect(roomFor('a_much_longer_name.go')).toBeGreaterThan(roomFor('short.go'))
    expect(roomFor('a/one.go', 'a/b/short.go')).toBeGreaterThan(roomFor('short.go'))
  })

  it('counts folders that are closed too, so that no click moves the edge', () => {
    expect(roomFor('a.go', 'deep/a_much_longer_name.go')).toBeGreaterThan(roomFor('a.go', 'deep/b.go'))
  })

  it('is nothing without files', () => {
    expect(treeRoom([])).toBe(0)
  })
})

describe('treeOrder', () => {
  it('puts the diffs in the order the tree lists them', () => {
    expect(treeOrder(files).map((f) => f.filename)).toEqual([
      'internal/server/api.go',
      'web/src/app/main.tsx',
      'web/src/app/route.ts',
      'web/src/ui/Icon9.tsx',
      'web/src/ui/Icon10.tsx',
      'README.md',
    ])
  })
})

describe('filterFiles', () => {
  it('keeps files whose path holds every word, case ignored', () => {
    expect(filterFiles(files, 'APP ts').map((f) => f.filename)).toEqual([
      'web/src/app/main.tsx',
      'web/src/app/route.ts',
    ])
  })
  it('matches the previous name of a renamed file', () => {
    const moved = file('b/new.go', { status: 'renamed', previous_filename: 'a/old.go' })
    expect(filterFiles([moved], 'old')).toEqual([moved])
  })
  it('keeps every file for a blank query', () => {
    expect(filterFiles(files, '  ')).toHaveLength(files.length)
  })
})

describe('visibleRows', () => {
  it('shows children only under an open folder, with their ARIA level and position', () => {
    const rows = visibleRows(buildTree(files), new Set(['dir:web/src/app']))
    expect(rows.map((r) => `${r.level}:${r.node.name}`)).toEqual([
      '1:internal/server',
      '2:api.go',
      '1:web/src',
      '2:app',
      '2:ui',
      '3:Icon9.tsx',
      '3:Icon10.tsx',
      '1:README.md',
    ])
    const app = rows.find((r) => r.node.name === 'app')
    expect(app).toMatchObject({ open: false, parent: 'dir:web/src', setSize: 2, posInSet: 1 })
  })
})

describe('fileAnchor', () => {
  it('makes a safe id and never gives two paths the same one', () => {
    expect(fileAnchor('a/b.ts')).toMatch(/^diff-[\w-]+$/)
    expect(fileAnchor('a-b')).not.toBe(fileAnchor('a_b'))
    expect(fileAnchor('a/b')).not.toBe(fileAnchor('a-b'))
    expect(fileAnchor('a-2f-b')).not.toBe(fileAnchor('a/b'))
  })
})
