import { useCallback, useEffect, useRef, useState, type Ref } from 'react'
import { useHighlighter } from '../../lib/highlight'
import { safeHref } from '../../lib/safeHref'
import { Button, Cell, Drawer, ErrorState, LinkButton, Note, SearchField, Skeleton } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { filesOf, usePrFilesQuery } from './api'
import { FileSection } from './FileSection'
import { FileTree } from './FileTree'
import { buildTree, fileAnchor, filterFiles, treeOrder } from './tree'
import { filesTotals, filesUrl, startsCollapsed, tooLong } from './files'
import type { PrFile, PrSummary } from './types'
import './files.css'

const count = new Intl.NumberFormat('en-US')

const metaOf = (files: PrFile[]): string => {
  const { additions, deletions } = filesTotals(files)
  return `${count.format(files.length)} ${files.length === 1 ? 'file' : 'files'} · +${count.format(additions)} −${count.format(deletions)}`
}

const SCROLL_LOCK_MS = 1200

const FAR_SCREENS = 3

const scrollsItself = (el: HTMLElement): boolean => getComputedStyle(el).overflowY !== 'visible'

const reduced = (): boolean =>
  typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

export type FilesListProps = {
  files: PrFile[]
  truncated: boolean
  prUrl: string
  overrides: ReadonlyMap<string, boolean>
  onToggle: (file: PrFile, open: boolean) => void
  highlighter: ReturnType<typeof useHighlighter>
}

export const isOpen = (f: PrFile, overrides: ReadonlyMap<string, boolean>): boolean =>
  overrides.get(f.filename) ?? !startsCollapsed(f)

/** The files of a pull request, each collapsible; a long file starts collapsed. */
export const FilesList = ({ files, truncated, prUrl, overrides, onToggle, highlighter }: FilesListProps) => {
  const onProvider = safeHref(filesUrl(prUrl))
  const lazy = tooLong(files.filter((f) => isOpen(f, overrides)))
  if (files.length === 0) return <Note icon="info">This pull request changes no files.</Note>
  return (
    <div className="files">
      {truncated ? (
        <div className="file-note">
          <Note icon="alert" tone="warn">
            Only the first {files.length} files are shown.
          </Note>
          {onProvider ? (
            <LinkButton href={onProvider} icon="external" external label="Open every file on GitHub">
              All files on GitHub
            </LinkButton>
          ) : null}
        </div>
      ) : null}
      {files.map((f) => (
        <FileSection
          key={f.filename}
          file={f}
          open={isOpen(f, overrides)}
          onToggle={onToggle}
          highlighter={highlighter}
          prUrl={prUrl}
          lazy={lazy}
        />
      ))}
    </div>
  )
}

const revealRow = (scroller: HTMLElement | null, key: string) => {
  const row = scroller?.querySelector<HTMLElement>(`[data-tree-key="${CSS.escape(key)}"]`)
  if (!scroller || !row) return
  const top = row.offsetTop
  const bottom = top + row.offsetHeight
  if (top < scroller.scrollTop) scroller.scrollTop = top
  else if (bottom > scroller.scrollTop + scroller.clientHeight)
    scroller.scrollTop = bottom - scroller.clientHeight
}

type TreePaneProps = {
  files: PrFile[]
  filter: string
  onFilter: (v: string) => void
  shut: ReadonlySet<string>
  active: string | null
  onToggle: (dir: string) => void
  onPick: (filename: string) => void
  scrollRef?: Ref<HTMLDivElement>
}

const TreePane = ({ files, filter, onFilter, shut, active, onToggle, onPick, scrollRef }: TreePaneProps) => {
  const nodes = buildTree(filterFiles(files, filter))
  return (
    <>
      <div className="files-tree-search">
        <SearchField
          label="Filter changed files"
          placeholder="Filter files"
          value={filter}
          onChange={onFilter}
        />
      </div>
      <div className="files-tree-scroll" ref={scrollRef}>
        <FileTree
          nodes={nodes}
          shut={filter.trim() === '' ? shut : new Set()}
          active={active}
          label="Changed files"
          onToggle={onToggle}
          onPick={onPick}
        />
      </div>
    </>
  )
}

/** The Files changed panel: a file tree beside the diffs (a drawer on narrow screens), a filter, and the tree follows the diff in view; it reads the files and loads the highlighter only once it is on screen. */
export const PrFiles = ({ pr }: { pr: PrSummary }) => {
  const { data, isLoading, isError, error, refetch } = usePrFilesQuery(filesOf(pr))
  const highlighter = useHighlighter()
  const [overrides, setOverrides] = useState<ReadonlyMap<string, boolean>>(new Map())
  const [filter, setFilter] = useState('')
  const [shut, setShut] = useState<ReadonlySet<string>>(new Set())
  const [active, setActive] = useState<string | null>(null)
  const [drawer, setDrawer] = useState(false)
  const diffs = useRef<HTMLDivElement>(null)
  const tree = useRef<HTMLDivElement>(null)
  const lockUntil = useRef(0)
  const files = treeOrder(data?.files ?? [])
  const shown = filterFiles(files, filter)
  const shownKey = shown.map((f) => f.filename).join('\n')
  const setAll = (open: boolean) => setOverrides(new Map(files.map((f) => [f.filename, open])))
  const toggle = useCallback(
    (f: PrFile, open: boolean) => setOverrides((prev) => new Map(prev).set(f.filename, open)),
    [],
  )
  const anyOpen = files.some((f) => isOpen(f, overrides))
  const current = active ?? shown[0]?.filename ?? null

  const flipDir = (dir: string) =>
    setShut((prev) => {
      const next = new Set(prev)
      if (!next.delete(dir)) next.add(dir)
      return next
    })

  const pick = (filename: string) => {
    setOverrides((prev) => (prev.get(filename) === true ? prev : new Map(prev).set(filename, true)))
    setActive(filename)
    setDrawer(false)
    const section = diffs.current?.querySelector<HTMLElement>(`#${CSS.escape(fileAnchor(filename))}`)
    if (!section) return
    lockUntil.current = performance.now() + SCROLL_LOCK_MS
    const far = Math.abs(section.getBoundingClientRect().top) > FAR_SCREENS * innerHeight
    section.scrollIntoView({ block: 'start', behavior: far || reduced() ? 'auto' : 'smooth' })
  }

  useEffect(
    function followTheDiffInView() {
      const root = diffs.current
      if (!root || shownKey === '') return undefined
      const inView = new Set<Element>()
      const io = new IntersectionObserver(
        (entries) => {
          for (const e of entries) {
            if (e.isIntersecting) inView.add(e.target)
            else inView.delete(e.target)
          }
          if (performance.now() < lockUntil.current) return
          const top = [...inView].toSorted(
            (a, b) => a.getBoundingClientRect().top - b.getBoundingClientRect().top,
          )[0]
          const name = top?.getAttribute('data-file')
          if (name) setActive(name)
        },
        { root: scrollsItself(root) ? root : null, rootMargin: '0px 0px -88% 0px', threshold: 0 },
      )
      for (const el of root.querySelectorAll('[data-file]')) io.observe(el)
      return () => io.disconnect()
    },
    [shownKey],
  )

  useEffect(
    function keepTheActiveRowInView() {
      if (current) revealRow(tree.current, current)
    },
    [current],
  )

  const paneProps = {
    files,
    filter,
    onFilter: setFilter,
    shut,
    active: current,
    onToggle: flipDir,
    onPick: pick,
  }

  return (
    <Cell
      id="pr-files"
      size="fill"
      title="Files changed"
      meta={data ? metaOf(files) : undefined}
      metaReserve="000 files · +00,000 −00,000"
      info="Every file this pull request changes at its latest commit, with the diff and syntax colors. The tree beside it lists the files by folder; a long file starts collapsed."
      actions={
        files.length > 0 ? (
          <>
            <Button
              variant="secondary"
              icon="list"
              className="files-tree-toggle"
              aria-haspopup="dialog"
              onClick={() => setDrawer(true)}
            >
              Files
            </Button>
            <Button variant="secondary" onClick={() => setAll(!anyOpen)}>
              {anyOpen ? 'Collapse all' : 'Expand all'}
            </Button>
          </>
        ) : undefined
      }
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <div className="files-split">
          <nav className="files-tree-pane" aria-label="Changed files">
            <div className="files-tree-scroll">
              <Skeleton lines={10} />
            </div>
          </nav>
          <div className="files-diffs">
            <Skeleton lines={8} />
          </div>
        </div>
      ) : (
        <div className="files-split">
          {files.length > 0 ? (
            <nav className="files-tree-pane" aria-label="Changed files">
              <TreePane {...paneProps} scrollRef={tree} />
            </nav>
          ) : null}
          <div className="files-diffs" ref={diffs}>
            {shown.length === 0 && files.length > 0 ? (
              <GuidedEmpty
                title="No file matches"
                why={`No changed file has “${filter.trim()}” in its path.`}
                action={{ kind: 'button', label: 'Clear the filter', onClick: () => setFilter('') }}
              />
            ) : (
              <FilesList
                files={shown}
                truncated={data.truncated}
                prUrl={pr.url}
                overrides={overrides}
                onToggle={toggle}
                highlighter={highlighter}
              />
            )}
          </div>
          <Drawer
            open={drawer}
            onClose={() => setDrawer(false)}
            label="Changed files"
            className="files-drawer"
          >
            <div className="files-drawer-body">
              <div className="files-drawer-head">
                <h2 className="files-drawer-title">Changed files</h2>
                <Button
                  variant="ghost"
                  icon="x"
                  aria-label="Close the file list"
                  onClick={() => setDrawer(false)}
                />
              </div>
              <TreePane {...paneProps} />
            </div>
          </Drawer>
        </div>
      )}
    </Cell>
  )
}
