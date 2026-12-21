import { useEffect, useId, useRef, useState } from 'react'
import { plural } from '../../lib/format'
import { Collapse, Icon, Note, Tooltip } from '../../ui'
import { revealBlock } from '../../ui/reveal'
import { ms } from './derive'
import { cutText } from './evidence'
import { failedPath, innerCount, stepTree, type StepNode } from './stepPath'
import type { E2EAttempt, E2EStep } from './types'

type StepListProps = { nodes: StepNode[]; path: number[]; longest: number; level?: number }

const Name = ({ step: s, inner }: { step: E2EStep; inner: number }) => (
  <>
    {s.failed ? (
      <span className="status-icon tone-danger" role="img" aria-label="Failed">
        <Icon name="x" size={14} />
      </span>
    ) : (
      <span className="e2e-step-dot" aria-hidden />
    )}
    <span className="clip">{s.title}</span>
    {inner > 0 ? (
      <>
        <span className="row-count mono" aria-hidden>
          {inner}
        </span>
        <span className="visually-hidden">, {plural(inner, 'step')} inside</span>
      </>
    ) : null}
  </>
)

const Step = ({
  node,
  path,
  longest,
  level,
}: Omit<Required<StepListProps>, 'nodes'> & { node: StepNode }) => {
  const [open, setOpen] = useState(path.includes(node.at))
  const body = useId()
  const s = node.step
  const group = node.inner.length > 0
  return (
    <li className={s.failed ? 'e2e-step is-failed' : 'e2e-step'}>
      <div
        className={group ? 'e2e-step-row is-group' : 'e2e-step-row'}
        style={{ ['--level' as string]: Math.min(6, level) }}
        data-failed-step={path.at(-1) === node.at ? '' : undefined}
      >
        <Tooltip title={<span className="e2e-tip-text">{s.error ? `${s.title}. ${s.error}` : s.title}</span>}>
          {(bind) =>
            group ? (
              <button
                type="button"
                className="e2e-step-name"
                aria-expanded={open}
                aria-controls={body}
                onClick={() => setOpen(!open)}
                {...bind}
              >
                <Icon name="chevron-down" size={14} className={open ? 'row-caret' : 'row-caret is-closed'} />
                <Name step={s} inner={innerCount(node)} />
              </button>
            ) : (
              <span className="e2e-step-name" tabIndex={0} {...bind}>
                <Name step={s} inner={0} />
              </span>
            )
          }
        </Tooltip>
        <span className="e2e-step-bar" aria-hidden>
          <span style={{ inlineSize: `${(100 * s.duration_ms) / longest}%` }} />
        </span>
        <span className="mono e2e-step-time">{ms(s.duration_ms)}</span>
        <span className="mono muted e2e-step-at">{s.offset_ms === null ? '' : `at ${ms(s.offset_ms)}`}</span>
      </div>
      {group ? (
        <Collapse open={open} id={body}>
          <StepList nodes={node.inner} path={path} longest={longest} level={level + 1} />
        </Collapse>
      ) : null}
    </li>
  )
}

const StepList = ({ nodes, path, longest, level = 0 }: StepListProps) => (
  <ol className="e2e-steps">
    {nodes.map((n) => (
      <Step key={n.at} node={n} path={path} longest={longest} level={level} />
    ))}
  </ol>
)

/** The steps of an attempt in order, with the share of the time each one took. A step with steps inside is folded, except on the way to the one that failed, which is in view from the start. */
export const Steps = ({ attempt }: { attempt: E2EAttempt }) => {
  const list = useRef<HTMLDivElement>(null)
  useEffect(function showFailedStep() {
    const row = list.current?.querySelector('[data-failed-step]')
    const panel = list.current?.closest('.cell-body')
    if (row && panel) revealBlock(panel, row)
  }, [])
  return (
    <div className="e2e-steps-box" ref={list}>
      <StepList
        nodes={stepTree(attempt.steps)}
        path={failedPath(attempt.steps)}
        longest={Math.max(1, ...attempt.steps.map((s) => s.duration_ms))}
      />
      {attempt.steps_cut > 0 ? <Note icon="info">{cutText(attempt.steps_cut)}</Note> : null}
    </div>
  )
}
