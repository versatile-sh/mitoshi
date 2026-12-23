import { useRef, useState, type CSSProperties, type KeyboardEvent } from 'react'
import { Icon, type IconName } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Caret } from '../run/Caret'
import { visibleRows, type TreeNode, type TreeRow } from './tree'
import type { FileStatus } from './types'

const statusIcon: Record<FileStatus, IconName> = {
  added: 'file-added',
  removed: 'file-removed',
  modified: 'file-modified',
  changed: 'file-modified',
  unchanged: 'file',
  renamed: 'file-renamed',
  copied: 'file-renamed',
}

const statusName: Record<FileStatus, string> = {
  added: 'added',
  removed: 'removed',
  modified: 'modified',
  changed: 'changed',
  unchanged: 'unchanged',
  renamed: 'renamed',
  copied: 'copied',
}

export type FileTreeProps = {
  nodes: TreeNode[]
  shut: ReadonlySet<string>
  active: string | null
  label: string
  onToggle: (dir: string) => void
  onPick: (filename: string) => void
  addressFor?: ((filename: string) => string) | undefined
}

const Row = ({
  row,
  active,
  focusable,
  address,
  onActivate,
  onFocus,
}: {
  row: TreeRow
  active: boolean
  focusable: boolean
  address: string | undefined
  onActivate: () => void
  onFocus: () => void
}) => {
  const { node } = row
  const style: CSSProperties = { ['--tree-level' as string]: row.level - 1 }
  const common = {
    role: 'treeitem',
    'aria-level': row.level,
    'aria-setsize': row.setSize,
    'aria-posinset': row.posInSet,
    tabIndex: focusable ? 0 : -1,
    'data-tree-key': node.key,
    'data-context': address,
    onClick: onActivate,
    onFocus,
    style,
  } as const
  if (node.kind === 'dir')
    return (
      <div {...common} aria-expanded={row.open} className="tree-row is-dir">
        <Caret open={row.open} />
        <Icon name="folder" size={14} className="tree-glyph" />
        <ClipText className="tree-name" tabbable={false}>
          {node.name}
        </ClipText>
      </div>
    )
  const f = node.file
  return (
    <div
      {...common}
      aria-selected={active}
      aria-label={`${f.filename}, ${statusName[f.status]}, ${f.additions} added, ${f.deletions} removed`}
      className={active ? 'tree-row is-file is-active' : 'tree-row is-file'}
    >
      <Icon name={statusIcon[f.status]} size={14} className={`tree-glyph is-${f.status}`} />
      <ClipText className="tree-name" tip={f.filename} tabbable={false}>
        {node.name}
      </ClipText>
      <span className="tree-counts mono" aria-hidden>
        {f.additions > 0 ? <span className="file-add">+{f.additions}</span> : null}
        {f.deletions > 0 ? <span className="file-del">−{f.deletions}</span> : null}
      </span>
    </div>
  )
}

/** The changed files as a keyboard tree: arrows move, Right and Left open and close a folder or step in and out, Home and End jump, Enter or Space opens a file's diff. */
export const FileTree = ({ nodes, shut, active, label, onToggle, onPick, addressFor }: FileTreeProps) => {
  const rows = visibleRows(nodes, shut)
  const [focused, setFocused] = useState<string | null>(null)
  const box = useRef<HTMLDivElement>(null)
  const current =
    rows.find((r) => r.node.key === focused)?.node.key ??
    rows.find((r) => r.node.key === active)?.node.key ??
    rows[0]?.node.key ??
    null
  const focusRow = (key: string | undefined) => {
    if (key === undefined) return
    setFocused(key)
    box.current?.querySelector<HTMLElement>(`[data-tree-key="${CSS.escape(key)}"]`)?.focus()
  }
  const activate = (row: TreeRow) => {
    if (row.node.kind === 'dir') onToggle(row.node.key)
    else onPick(row.node.file.filename)
  }
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const at = rows.findIndex((r) => r.node.key === current)
    const row = rows[at]
    if (!row) return
    const move = (i: number) => focusRow(rows[Math.max(0, Math.min(rows.length - 1, i))]?.node.key)
    switch (e.key) {
      case 'ArrowDown':
        move(at + 1)
        break
      case 'ArrowUp':
        move(at - 1)
        break
      case 'Home':
        move(0)
        break
      case 'End':
        move(rows.length - 1)
        break
      case 'ArrowRight':
        if (row.node.kind !== 'dir') return
        if (!row.open) onToggle(row.node.key)
        else move(at + 1)
        break
      case 'ArrowLeft':
        if (row.node.kind === 'dir' && row.open) onToggle(row.node.key)
        else if (row.parent !== null) focusRow(row.parent)
        else return
        break
      case 'Enter':
      case ' ':
        activate(row)
        break
      default:
        return
    }
    e.preventDefault()
  }
  if (rows.length === 0) return <p className="tree-empty muted">No file matches.</p>
  return (
    <div ref={box} className="tree" role="tree" aria-label={label} onKeyDown={onKeyDown}>
      {rows.map((row) => (
        <Row
          key={row.node.key}
          row={row}
          active={row.node.kind === 'file' && row.node.key === active}
          focusable={row.node.key === current}
          address={row.node.kind === 'file' ? addressFor?.(row.node.file.filename) : undefined}
          onActivate={() => {
            setFocused(row.node.key)
            activate(row)
          }}
          onFocus={() => setFocused(row.node.key)}
        />
      ))}
    </div>
  )
}
