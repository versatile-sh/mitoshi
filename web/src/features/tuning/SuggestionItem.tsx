import { useId } from 'react'
import { href } from '../../app/route'
import { duration } from '../../lib/format'
import {
  Badge,
  CodeBlock,
  Collapse,
  Icon,
  KeyValueList,
  LinkButton,
  type KeyValueItem,
  type Tone,
} from '../../ui'
import { money } from '../cost/derive'
import { effectsOf, placeOf, titleOf, type Confidence, type Suggestion } from './report'

const level: Record<Confidence, { text: string; tone: Tone }> = {
  high: { text: 'High confidence', tone: 'ok' },
  medium: { text: 'Medium confidence', tone: 'info' },
  low: { text: 'Low confidence', tone: 'neutral' },
}

const moved = (n: number, text: string, words: [string, string]): string =>
  `${text} ${n >= 0 ? words[0] : words[1]}`

const factsOf = (s: Suggestion): KeyValueItem[] => {
  const v = s.saving
  const best = v.bestCase ? { hint: 'The best case' } : {}
  const items: KeyValueItem[] = []
  if (v.wallS !== 0)
    items.push({
      key: 'Each run',
      value: moved(v.wallS, duration(Math.abs(v.wallS)), ['faster', 'slower']),
      ...best,
    })
  if (v.runnerS !== 0)
    items.push({
      key: 'Runner time of a run',
      value: moved(v.runnerS, duration(Math.abs(v.runnerS)), ['less', 'more']),
    })
  if (v.costMicros !== 0)
    items.push({
      key: 'Cost of a run',
      value: moved(v.costMicros, money(Math.abs(v.costMicros)), ['less', 'more']),
    })
  if (v.monthWallS !== null && v.monthWallS !== 0)
    items.push({
      key: 'Waiting in 30 days',
      value: moved(v.monthWallS, duration(Math.abs(v.monthWallS)), ['less', 'more']),
      hint: 'At the pace of the range',
    })
  if (v.monthCostMicros !== null && v.monthCostMicros !== 0)
    items.push({
      key: 'Cost in 30 days',
      value: moved(v.monthCostMicros, money(Math.abs(v.monthCostMicros)), ['less', 'more']),
      hint: 'At the pace of the range',
    })
  return items
}

/** One change worth making: what it is and what it gives, and, once opened, how that was estimated, what to look out for and the YAML to paste. */
export const SuggestionItem = ({
  s,
  open,
  onToggle,
}: {
  s: Suggestion
  open: boolean
  onToggle: () => void
}) => {
  const id = useId()
  const effects = effectsOf(s.saving)
  const { text, tone } = level[s.confidence]
  const facts = factsOf(s)
  const title = titleOf(s)
  return (
    <li className={open ? 'tn-item is-open' : 'tn-item'}>
      <button
        type="button"
        className="tn-head"
        aria-expanded={open}
        aria-controls={id}
        data-context={href({ name: 'repo', repo: s.repo, tab: 'workflows', workflow: s.workflow })}
        onClick={onToggle}
      >
        <span className="tn-what">
          <span className="tn-title">{title}</span>
          <span className="tn-place">{placeOf(s)}</span>
        </span>
        <span className="tn-effects">
          {effects.map((e) => (
            <span key={e.key} className={`tn-effect tone-${e.tone}`}>
              {e.text}
            </span>
          ))}
        </span>
        <Badge tone={tone}>{text}</Badge>
        <span className="tn-caret">
          <Icon name="chevron" size={14} />
        </span>
      </button>
      <Collapse open={open} id={id}>
        <div className="tn-body">
          <div className="tn-why">
            {facts.length > 0 ? <KeyValueList items={facts} /> : null}
            <p>{s.method}</p>
            {s.caution ? (
              <p>
                <strong>Before you change it. </strong>
                {s.caution}
              </p>
            ) : null}
            {s.edits.length > 0 ? (
              <LinkButton
                variant="secondary"
                href={href({
                  name: 'tuning',
                  tab: 'what-if',
                  only: s.repo,
                  workflow: s.workflow,
                  edits: s.edits,
                })}
              >
                Try it in What if
              </LinkButton>
            ) : null}
          </div>
          {s.yaml ? <CodeBlock code={s.yaml.trimEnd()} label={`YAML: ${title}`} /> : null}
        </div>
      </Collapse>
    </li>
  )
}
