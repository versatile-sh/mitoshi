import type { Highlighter } from '../../lib/highlight'
import { safeHref } from '../../lib/safeHref'
import { Badge, Icon, LinkButton, Note } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Caret } from '../run/Caret'
import { DiffView } from './DiffView'
import { fileAnchor } from './tree'
import { fileTitle, filesUrl, noDiff, noDiffText, statusTone } from './files'
import type { PrFile } from './types'

export type FileSectionProps = {
  file: PrFile
  open: boolean
  onToggle: () => void
  highlighter: Highlighter | null
  prUrl: string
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

const Body = ({ file, highlighter, prUrl }: Omit<FileSectionProps, 'open' | 'onToggle'>) => {
  const lang = highlighter?.languageOf(file.filename) ?? null
  const none = noDiff(file)
  const onProvider = safeHref(filesUrl(prUrl))
  if (none !== null)
    return (
      <div className="file-note">
        <Note icon="info">{noDiffText[none]}</Note>
        {onProvider ? (
          <LinkButton
            href={onProvider}
            icon="external"
            external
            label={`Open ${file.filename} on GitHub`}
          >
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

/** One changed file: a disclosure header with its status and counts, and its diff while open. */
export const FileSection = ({ file, open, onToggle, highlighter, prUrl }: FileSectionProps) => {
  const { name, from } = fileTitle(file)
  const anchor = fileAnchor(file.filename)
  const id = `${anchor}-body`
  return (
    <section
      id={anchor}
      data-file={file.filename}
      className={open ? 'file is-open' : 'file'}
      aria-label={file.filename}
    >
      <h3 className="file-head">
        <button
          type="button"
          className="file-toggle"
          aria-expanded={open}
          aria-controls={id}
          onClick={onToggle}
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
        {open ? <Body file={file} highlighter={highlighter} prUrl={prUrl} /> : null}
      </div>
    </section>
  )
}
