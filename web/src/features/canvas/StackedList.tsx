import { duration } from '../../lib/format'
import { Badge, StatusIcon } from '../../ui'
import type { Placed } from './layout'
import { ariaOf, severityTone, stateOf } from './NodeCard'
import type { NodeStats } from './stats'

export type StackedListProps = {
  items: Placed[]
  titles: ReadonlyMap<string, string>
  stats: ReadonlyMap<string, NodeStats>
  selected: string | null
  onActivate: (item: Placed) => void
}

export const StackedList = ({ items, titles, stats, selected, onActivate }: StackedListProps) => {
  const stages: Placed[][] = []
  for (const it of items) stages[it.depth] = [...(stages[it.depth] ?? []), it]
  return (
    <ol className="cv-stages" aria-label="Pipeline stages">
      {stages.map((stage, i) => (
        <li key={i} className="cv-stage">
          <h3 className="cv-stage-name">Stage {i + 1}</h3>
          <ul>
            {stage.map((it) => {
              const s = stats.get(it.id)
              const title = titles.get(it.id) ?? it.id
              if (!s) return null
              const picked = it.members.includes(selected ?? '') || it.id === selected
              return (
                <li key={it.id}>
                  <button
                    type="button"
                    className={`cv-row is-${stateOf(s)}${picked ? ' is-selected' : ''}`}
                    aria-label={ariaOf(title, s)}
                    aria-pressed={it.kind === 'group' ? undefined : picked}
                    aria-expanded={it.kind === 'group' ? false : undefined}
                    onClick={() => onActivate(it)}
                  >
                    <StatusIcon status={s.status} conclusion={s.conclusion} size={16} />
                    <span className="cv-row-title">{title}</span>
                    {it.kind === 'group' ? <span className="mono muted">{s.count} jobs</span> : null}
                    {s.findings > 0 && s.top_severity ? (
                      <Badge tone={severityTone[s.top_severity]}>{s.findings}</Badge>
                    ) : null}
                    <span className="mono cv-row-dur">{duration(s.duration_s)}</span>
                  </button>
                </li>
              )
            })}
          </ul>
        </li>
      ))}
    </ol>
  )
}
