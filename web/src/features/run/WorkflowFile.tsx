import type { ReactNode } from 'react'
import { shortSha } from '../../lib/format'
import { useHighlighter, type Highlighter } from '../../lib/highlight'
import { isNotFound } from '../../lib/problem'
import { safeHref } from '../../lib/safeHref'
import { Cell, CopyButton, ErrorState, LinkButton, Note, Skeleton } from '../../ui'
import { SyntaxText } from '../../ui/SyntaxText'
import type { RunKey } from '../../api/api'
import { useRunWorkflowQuery, type WorkflowFile } from './workflowApi'
import './workflow.css'

export type WorkflowTextProps = {
  file: WorkflowFile
  highlighter: Highlighter | null
  notes?: ReadonlyMap<number, ReactNode>
}

/** The workflow file with line numbers; the language comes from its path. A note is shown under the 1-based line it is keyed by. */
export const WorkflowText = ({ file, highlighter, notes }: WorkflowTextProps) => {
  const lang = highlighter?.languageOf(file.path) ?? null
  const lines = file.text.replace(/\n$/, '').split('\n')
  return (
    <div className="wf-scroll" tabIndex={0} role="region" aria-label={`Contents of ${file.path}`}>
      <ol className="wf-lines">
        {lines.map((line, i) => (
          <li key={i} className={notes?.has(i + 1) ? 'wf-line has-note' : 'wf-line'}>
            <span className="wf-no" aria-hidden="true">
              {i + 1}
            </span>
            <code className="wf-code">
              {line === '' ? ' ' : <SyntaxText text={line} lang={lang} highlighter={highlighter} />}
            </code>
            {notes?.has(i + 1) ? <div className="wf-note">{notes.get(i + 1)}</div> : null}
          </li>
        ))}
      </ol>
    </div>
  )
}

/** The workflow file the run executed, at the commit it ran on, with a link to it on the provider. */
export const RunWorkflow = ({ run }: { run: RunKey }) => {
  const { data, isLoading, isError, error, refetch } = useRunWorkflowQuery(run)
  const highlighter = useHighlighter()
  const link = safeHref(data?.url)
  const missing = isError && isNotFound(error)
  return (
    <Cell
      id="run-workflow"
      size="flow"
      reason="The workflow file is the content of its tab and scrolls inside its own box, which is tied to the screen height."
      title="Workflow file"
      meta={data ? `${data.path} · ${shortSha(data.sha)}` : undefined}
      info="The workflow file this run executed, read at the commit it ran on, so it is the file as it was and not as it is now."
      actions={
        data ? (
          <>
            <CopyButton text={data.text} subject="workflow file" />
            {link ? (
              <LinkButton href={link} icon="external" external label="Open the workflow file on the provider">
                View on provider
              </LinkButton>
            ) : null}
          </>
        ) : undefined
      }
    >
      {missing ? (
        <Note icon="info">This run has no workflow file to show.</Note>
      ) : isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={10} />
      ) : (
        <>
          <WorkflowText file={data} highlighter={highlighter} />
          {data.truncated ? (
            <Note icon="alert" tone="warn">
              The file is long and is cut here.
            </Note>
          ) : null}
        </>
      )}
    </Cell>
  )
}
