import { emsOf, MONO_EM } from '../../lib/textWidth'
import type { PrFile } from './types'

export type TreeFile = { kind: 'file'; key: string; name: string; file: PrFile }

export type TreeDir = {
  kind: 'dir'
  key: string
  name: string
  children: TreeNode[]
  additions: number
  deletions: number
  count: number
}

export type TreeNode = TreeFile | TreeDir

type Draft = { dirs: Map<string, Draft>; files: PrFile[] }

const byName = (a: string, b: string): number =>
  a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' })

const grow = (files: PrFile[]): Draft => {
  const root: Draft = { dirs: new Map(), files: [] }
  for (const f of files) {
    const parts = f.filename.split('/')
    let at = root
    for (const part of parts.slice(0, -1)) {
      const next = at.dirs.get(part) ?? { dirs: new Map(), files: [] }
      at.dirs.set(part, next)
      at = next
    }
    at.files.push(f)
  }
  return root
}

const leaf = (path: string): string => path.slice(path.lastIndexOf('/') + 1)

const settle = (draft: Draft, prefix: string): TreeNode[] => {
  const dirs = [...draft.dirs.entries()]
    .toSorted(([a], [b]) => byName(a, b))
    .map(([name, sub]): TreeDir => {
      let label = name
      let path = `${prefix}${name}`
      let at = sub
      let only = at.files.length === 0 && at.dirs.size === 1 ? [...at.dirs.entries()][0] : undefined
      while (only) {
        const [next, deeper] = only
        label = `${label}/${next}`
        path = `${path}/${next}`
        at = deeper
        only = at.files.length === 0 && at.dirs.size === 1 ? [...at.dirs.entries()][0] : undefined
      }
      const children = settle(at, `${path}/`)
      const files = children.flatMap(filesOf)
      return {
        kind: 'dir',
        key: `dir:${path}`,
        name: label,
        children,
        additions: files.reduce((s, f) => s + f.additions, 0),
        deletions: files.reduce((s, f) => s + f.deletions, 0),
        count: files.length,
      }
    })
  const files = draft.files
    .toSorted((a, b) => byName(leaf(a.filename), leaf(b.filename)))
    .map((file): TreeFile => ({ kind: 'file', key: file.filename, name: leaf(file.filename), file }))
  return [...dirs, ...files]
}

/** Every changed file under a node, in tree order. */
export const filesOf = (node: TreeNode): PrFile[] =>
  node.kind === 'file' ? [node.file] : node.children.flatMap(filesOf)

/** The changed files as a tree: folders first, then files, each by name; a folder with one folder and no file inside joins it (`web/src`). */
export const buildTree = (files: PrFile[]): TreeNode[] => settle(grow(files), '')

/** The files in the order the tree lists them, which is the order their diffs follow. */
export const treeOrder = (files: PrFile[]): PrFile[] => buildTree(files).flatMap(filesOf)

/** The files whose path holds every word of the query, case ignored. */
export const filterFiles = (files: PrFile[], query: string): PrFile[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (words.length === 0) return files
  return files.filter((f) => {
    const hay = `${f.filename} ${f.previous_filename ?? ''}`.toLowerCase()
    return words.every((w) => hay.includes(w))
  })
}

export type TreeRow = {
  node: TreeNode
  level: number
  parent: string | null
  open: boolean
  setSize: number
  posInSet: number
}

/** The rows a reader sees: a folder's children follow it only while it is open; levels, set sizes and positions feed the tree's ARIA attributes. */
export const visibleRows = (nodes: TreeNode[], shut: ReadonlySet<string>): TreeRow[] => {
  const out: TreeRow[] = []
  const walk = (list: TreeNode[], level: number, parent: string | null) => {
    list.forEach((node, i) => {
      const open = node.kind === 'dir' && !shut.has(node.key)
      out.push({ node, level, parent, open, setSize: list.length, posInSet: i + 1 })
      if (node.kind === 'dir' && open) walk(node.children, level + 1, node.key)
    })
  }
  walk(nodes, 1, null)
  return out
}

const TEXT = 0.8125
const COUNT = 0.75
const DIR_MARKS = 5.5
const FILE_MARKS = 6.5

const countsOf = ({ additions, deletions }: PrFile): string =>
  [additions > 0 ? `+${additions}` : '', deletions > 0 ? `-${deletions}` : ''].join('')

const roomOf = (node: TreeNode, level: number): number =>
  node.kind === 'file'
    ? level + FILE_MARKS + MONO_EM * (TEXT * node.name.length + COUNT * countsOf(node.file).length)
    : Math.max(
        level + DIR_MARKS + TEXT * emsOf(node.name),
        ...node.children.map((child) => roomOf(child, level + 1)),
      )

/** How many rem the tree needs to show every name whole, with every folder open. */
export const treeRoom = (nodes: TreeNode[]): number =>
  Math.ceil(2 * Math.max(0, ...nodes.map((node) => roomOf(node, 0)))) / 2

/** The id of the section that holds a file's diff: every character outside `[A-Za-z0-9_]` is spelled out, so two paths never share an id. */
export const fileAnchor = (filename: string): string =>
  `diff-${filename.replace(/\W/g, (c) => `-${c.codePointAt(0)?.toString(36) ?? ''}-`)}`
