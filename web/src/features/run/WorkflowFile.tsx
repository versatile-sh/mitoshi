import { memo, useDeferredValue, useMemo, type ReactNode } from 'react'
import { shortSha } from '../../lib/format'
import { useHighlighter, type Highlighter } from '../../lib/highlight'
import { isNotFound } from '../../lib/problem'
import { safeHref } from '../../lib/safeHref'
import { Cell, CopyButton, Empty, ErrorState, LinkButton, Note, Skeleton } from '../../ui'
import { SyntaxText } from '../../ui/SyntaxText'
import type { RunKey } from '../../api/api'
import { useRunWorkflowQuery, type WorkflowFile } from './workflowApi'
import './workflow.css'

export type WorkflowTextProps = {
  file: WorkflowFile
  highlighter: Highlighter | null
  notes?: ReadonlyMap<number, ReactNode>
}

/** Lines of one block; the browser skips the blocks that are off screen. */
const BLOCK = 60

type BlockProps = Pick<WorkflowTextProps, 'highlighter' | 'notes'> & {
  from: number
  text: string
  lang: ReturnType<Highlighter['languageOf']>
}

const Block = memo(({ from, text, lang, highlighter, notes }: BlockProps) => {
  const lines = text.split('\n')
  return (
    <ol className="wf-lines" start={from + 1} style={{ ['--wf-count' as string]: lines.length }}>
      {lines.map((line, i) => {
        const no = from + i + 1
        const note = notes?.get(no)
        return (
          <li key={no} className={note ? 'wf-line has-note' : 'wf-line'}>
            <span className="wf-no" aria-hidden="true">
              {no}
            </span>
            <code className="wf-code">
              {line === '' ? ' ' : <SyntaxText text={line} lang={lang} highlighter={highlighter} />}
            </code>
            {note ? <div className="wf-note">{note}</div> : null}
          </li>
        )
      })}
    </ol>
  )
})
Block.displayName = 'Block'

/** The workflow file with line numbers; the language comes from its path. A note is shown under the 1-based line it is keyed by.
 * The first lines are there at once and the rest follows while they can already be read. */
export const WorkflowText = ({ file, highlighter, notes }: WorkflowTextProps) => {
  const lang = highlighter?.languageOf(file.path) ?? null
  const { blocks, widest } = useMemo(() => {
    const lines = file.text.replace(/\n$/, '').split('\n')
    return {
      blocks: Array.from({ length: Math.ceil(lines.length / BLOCK) }, (_, i) =>
        lines.slice(i * BLOCK, (i + 1) * BLOCK).join('\n'),
      ),
      widest: lines.reduce((most, l) => Math.max(most, l.length), 0),
    }
  }, [file.text])
  const shown = useDeferredValue(blocks.length, 1)
  return (
    <div className="wf-scroll" tabIndex={0} role="region" aria-label={`Contents of ${file.path}`}>
      <div className="wf-text" style={{ ['--wf-widest' as string]: widest }}>
        {blocks.slice(0, shown).map((text, i) => (
          <Block
            key={i}
            from={i * BLOCK}
            text={text}
            lang={lang}
            highlighter={highlighter}
            {...(notes ? { notes } : {})}
          />
        ))}
      </div>
    </div>
  )
}

/** The workflow file the run executed, at the commit it ran on, with a link to it on GitHub. */
export const RunWorkflow = ({ run }: { run: RunKey }) => {
  const { data, isLoading, isError, error, refetch } = useRunWorkflowQuery(run)
  const highlighter = useHighlighter()
  const link = safeHref(data?.url)
  const missing = isError && isNotFound(error)
  return (
    <Cell
      id="run-workflow"
      size="fill"
      title="Workflow file"
      meta={data ? `${data.path} · ${shortSha(data.sha)}` : undefined}
      info="The workflow file this run executed, read at the commit it ran on, so it is the file as it was and not as it is now."
      actions={
        data ? (
          <>
            <CopyButton text={data.text} subject="workflow file" />
            {link ? (
              <LinkButton href={link} icon="external" external label="Open the workflow file on GitHub">
                Open on GitHub
              </LinkButton>
            ) : null}
          </>
        ) : undefined
      }
    >
      {missing ? (
        <Empty title="No file to show">
          GitHub has no such file at the commit of this run. That happens when the commit is gone, for example
          after a forced push.
        </Empty>
      ) : isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={10} />
      ) : (
        <>
          <WorkflowText file={data} highlighter={highlighter} />
          {data.truncated ? (
            <Note icon="alert" tone="warn">
              The file is longer than this page shows. The rest of it is on GitHub.
            </Note>
          ) : null}
        </>
      )}
    </Cell>
  )
}
