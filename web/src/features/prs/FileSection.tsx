import { memo, useRef, type CSSProperties } from 'react'
import type { Highlighter } from '../../lib/highlight'
import { safeHref } from '../../lib/safeHref'
import { useNearView } from '../../lib/useNearView'
import { Badge, Icon, LinkButton, Note } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Caret } from '../run/Caret'
import { DiffView } from './DiffView'
import { fileAnchor } from './tree'
import { fileTitle, filesUrl, noDiff, noDiffText, rowsIn, statusTone } from './files'
import type { PrFile } from './types'

export type FileSectionProps = {
  file: PrFile
  open: boolean
  onToggle: (file: PrFile, open: boolean) => void
  highlighter: Highlighter | null
  prUrl: string
  lazy: boolean
  address?: string | undefined
}

const Counts = ({ file }: { file: PrFile }) => (
  <span className="file-counts mono">
    <span className="file-add" aria-label={`${file.additions} added`}>
      +{file.additions}
    </span>
    <span className="file-del" aria-label={`${file.deletions} removed`}>
      −{file.deletions}
    </span>
  </span>
)

const Rest = ({ patch }: { patch: string }) => {
  const { lines, hunks } = rowsIn(patch)
  const size: CSSProperties = { ['--diff-lines' as string]: lines, ['--diff-hunks' as string]: hunks }
  return <div className="diff-rest" style={size} />
}

const Body = ({
  file,
  highlighter,
  prUrl,
  lazy,
}: Omit<FileSectionProps, 'open' | 'onToggle' | 'address'>) => {
  const lang = highlighter?.languageOf(file.filename) ?? null
  const none = noDiff(file)
  const onProvider = safeHref(filesUrl(prUrl))
  if (none !== null)
    return (
      <div className="file-note">
        <Note icon="info">{noDiffText[none]}</Note>
        {onProvider ? (
          <LinkButton href={onProvider} icon="external" external label={`Open ${file.filename} on GitHub`}>
            View on GitHub
          </LinkButton>
        ) : null}
      </div>
    )
  return (
    <>
      <DiffView
        patch={file.patch ?? ''}
        lang={lang}
        highlighter={highlighter}
        label={`Changes in ${file.filename}`}
        lazy={lazy}
      />
      {file.patch_truncated ? (
        <div className="file-note">
          <Note icon="alert" tone="warn">
            This diff is long and is cut here.
          </Note>
          {onProvider ? (
            <LinkButton href={onProvider} icon="external" external label="Open the full diff on GitHub">
              Full diff on GitHub
            </LinkButton>
          ) : null}
        </div>
      ) : null}
    </>
  )
}

/** One changed file: a disclosure header with its status and counts, and its diff while open; `address` is the one of the file, for the right button. */
export const FileSection = memo((props: FileSectionProps) => {
  const { file, open, onToggle, highlighter, prUrl, lazy, address } = props
  const section = useRef<HTMLElement>(null)
  const near = useNearView(section, !lazy)
  const { name, from } = fileTitle(file)
  const anchor = fileAnchor(file.filename)
  const id = `${anchor}-body`
  return (
    <section
      ref={section}
      id={anchor}
      data-file={file.filename}
      className={['file', open && 'is-open', near && 'is-near'].filter(Boolean).join(' ')}
      aria-label={file.filename}
    >
      <h3 className="file-head" data-context={address}>
        <button
          type="button"
          className="file-toggle"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => onToggle(file, !open)}
        >
          <Caret open={open} />
          <Badge tone={statusTone[file.status]}>{file.status}</Badge>
          <span className="file-name">
            {from ? (
              <>
                <ClipText className="file-from" tabbable={false}>
                  {from}
                </ClipText>
                <Icon name="arrow-right" size={12} />
              </>
            ) : null}
            <ClipText className="file-path" tabbable={false}>
              {name}
            </ClipText>
          </span>
          <Counts file={file} />
        </button>
      </h3>
      <div id={id} className="file-body" hidden={!open}>
        {!open ? null : near || !file.patch ? (
          <Body file={file} highlighter={highlighter} prUrl={prUrl} lazy={lazy} />
        ) : (
          <Rest patch={file.patch} />
        )}
      </div>
    </section>
  )
})
FileSection.displayName = 'FileSection'
