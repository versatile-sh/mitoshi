import { useEffect, useRef, useState } from 'react'
import { runHref } from '../../app/route'
import { pendingPoll } from '../../api/api'
import { withAsking } from '../../api/quiet'
import { RouteLink } from '../../ui'
import { useDraftEffectQuery } from './api'
import { draftText, effectText, unjudgedText } from './effect'
import { EffectStrip } from './EffectStrip'
import type { AlertDraft, Counts, Effect } from './types'

const SETTLE_MS = 300

const useSettled = (draft: AlertDraft): AlertDraft => {
  const [settled, setSettled] = useState(draft)
  const latest = useRef(draft)
  const key = JSON.stringify(draft)
  useEffect(() => {
    latest.current = draft
  })
  useEffect(() => {
    const timer = setTimeout(() => setSettled(latest.current), SETTLE_MS)
    return () => clearTimeout(timer)
  }, [key])
  return settled
}

/** What a detector says about the last runs, as a strip and a sentence. */
export const EffectBox = ({ effect, counts }: { effect: Effect; counts: Counts | undefined }) => (
  <div className="fx-box">
    {counts ? <EffectStrip runs={effect.runs} counts={counts} label={effectText(counts)} /> : null}
    <p className="fx-line">{effectText(counts)}</p>
  </div>
)

/** What an unsaved rule or threshold would say about the last runs, asked again a moment after the last change. */
export const DraftBox = ({ draft, examples = false }: { draft: AlertDraft; examples?: boolean }) => {
  const settled = useSettled(draft)
  const [pending, setPending] = useState(0)
  const { data, isError, asking } = useDraftEffectQuery(settled, {
    ...pendingPoll(pending),
    selectFromResult: withAsking,
  })
  const left = data?.pending ?? 0
  if (left !== pending) setPending(left)
  if (isError) return <p className="fx-line muted">No preview: a value is missing or not valid.</p>
  if (!data) return <p className="fx-line muted">Trying it on the last runs</p>
  const text = draftText(data.draft, data.now)
  const note = left > 0 ? `reading ${left} more` : unjudgedText(data.draft)
  return (
    <div className="fx-box" aria-busy={asking}>
      <EffectStrip runs={data.runs} counts={data.draft} now={data.now} label={text} />
      <p className="fx-line" role="status">
        {text}
        {note ? <span className="muted">, {note}</span> : null}
      </p>
      {examples && data.examples.length > 0 ? (
        <ul className="fx-list" aria-label="Examples">
          {data.examples.map((e, i) => {
            const run = data.runs[e.run]
            return (
              <li key={`${e.run}-${e.job_id ?? i}-${e.step ?? ''}`}>
                {run ? (
                  <RouteLink
                    className="row-link"
                    to={runHref({ repo: run.repo, id: run.id, attempt: run.attempt })}
                  >
                    {run.workflow} {run.number ? `#${run.number}` : run.id}
                  </RouteLink>
                ) : null}{' '}
                <span className="muted">{[e.job, e.step].filter(Boolean).join(' / ') || e.title}</span>
              </li>
            )
          })}
        </ul>
      ) : null}
    </div>
  )
}
