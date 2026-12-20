import { useState } from 'react'
import { useHighlighter } from '../../lib/highlight'
import { safeHref } from '../../lib/safeHref'
import { Button, Cell, ErrorState, LinkButton, Note, Skeleton } from '../../ui'
import { usePrFilesQuery } from './api'
import { FileSection } from './FileSection'
import { filesTotals, filesUrl, startsCollapsed } from './files'
import type { PrFile, PrSummary } from './types'
import './files.css'

const HEAD = /^[0-9a-f]{40}$/

const plural = (n: number): string => `${n} ${n === 1 ? 'file' : 'files'}`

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
  if (files.length === 0) return <Note icon="info">This pull request changes no files.</Note>
  return (
    <div className="files">
      {truncated ? (
        <div className="file-note">
          <Note icon="alert" tone="warn">
            Only the first {files.length} files are shown.
          </Note>
          {onProvider ? (
            <LinkButton href={onProvider} icon="external" external label="Open every file on the provider">
              All files on provider
            </LinkButton>
          ) : null}
        </div>
      ) : null}
      {files.map((f) => {
        const open = isOpen(f, overrides)
        return (
          <FileSection
            key={f.filename}
            file={f}
            open={open}
            onToggle={() => onToggle(f, !open)}
            highlighter={highlighter}
            prUrl={prUrl}
          />
        )
      })}
    </div>
  )
}

/** The Files changed panel; it reads the files and loads the highlighter only once it is on screen. */
export const PrFiles = ({ pr }: { pr: PrSummary }) => {
  const head = HEAD.test(pr.head_sha) ? pr.head_sha : ''
  const { data, isLoading, isError, error, refetch } = usePrFilesQuery({
    repo: pr.repo,
    number: pr.number,
    head,
  })
  const highlighter = useHighlighter()
  const [overrides, setOverrides] = useState<ReadonlyMap<string, boolean>>(new Map())
  const files = data?.files ?? []
  const totals = filesTotals(files)
  const setAll = (open: boolean) => setOverrides(new Map(files.map((f) => [f.filename, open])))
  const toggle = (f: PrFile, open: boolean) => setOverrides((prev) => new Map(prev).set(f.filename, open))
  const anyOpen = files.some((f) => isOpen(f, overrides))
  return (
    <Cell
      id="pr-files"
      size="fill"
      title="Files changed"
      meta={data ? `${plural(files.length)} · +${totals.additions} −${totals.deletions}` : undefined}
      metaReserve="000 files · +00000 −00000"
      info="Every file this pull request changes at its latest commit, with the diff and syntax colors. A long file starts collapsed."
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={8} />
      ) : (
        <>
          {files.length > 0 ? (
            <div className="files-bar">
              <Button variant="secondary" onClick={() => setAll(!anyOpen)}>
                {anyOpen ? 'Collapse all' : 'Expand all'}
              </Button>
            </div>
          ) : null}
          <FilesList
            files={files}
            truncated={data.truncated}
            prUrl={pr.url}
            overrides={overrides}
            onToggle={toggle}
            highlighter={highlighter}
          />
        </>
      )}
    </Cell>
  )
}
