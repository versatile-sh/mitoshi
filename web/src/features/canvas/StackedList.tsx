import { duration } from '../../lib/format'
import { Badge, StatusIcon } from '../../ui'
import { ariaOf, severityTone, stateOf } from './Block'
import type { Placed } from './layout'
import type { NodeStats } from './stats'

export type StepRowData = { number: number; title: string; stats: NodeStats }

export type StackedListProps = {
  items: Placed[]
  titles: ReadonlyMap<string, string>
  stats: ReadonlyMap<string, NodeStats>
  selected: string | null
  openId: string | null
  steps: StepRowData[]
  selectedStep: number | null
  onActivate: (item: Placed) => void
  onStep: (n: number) => void
}

export const StackedList = ({
  items,
  titles,
  stats,
  selected,
  openId,
  steps,
  selectedStep,
  onActivate,
  onStep,
}: StackedListProps) => {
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
              const open = it.id === openId
              const job = it.kind === 'node'
              return (
                <li key={it.id}>
                  <button
                    type="button"
                    className={`cv-row is-${stateOf(s)}${picked ? ' is-selected' : ''}`}
                    aria-label={ariaOf(title, s, 'workflow')}
                    aria-expanded={job ? open : false}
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
                  {open && steps.length > 0 ? (
                    <ul className="cv-substeps" aria-label={`Steps of ${title}`}>
                      {steps.map((st) => (
                        <li key={st.number}>
                          <button
                            type="button"
                            className={`cv-row is-step is-${stateOf(st.stats)}${selectedStep === st.number ? ' is-selected' : ''}`}
                            aria-label={ariaOf(st.title, st.stats, 'job')}
                            aria-pressed={selectedStep === st.number}
                            onClick={() => onStep(st.number)}
                          >
                            <StatusIcon status={st.stats.status} conclusion={st.stats.conclusion} size={14} />
                            <span className="cv-row-title">{st.title}</span>
                            {st.stats.findings > 0 && st.stats.top_severity ? (
                              <Badge tone={severityTone[st.stats.top_severity]}>{st.stats.findings}</Badge>
                            ) : null}
                            <span className="mono cv-row-dur">{duration(st.stats.duration_s)}</span>
                          </button>
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </li>
              )
            })}
          </ul>
        </li>
      ))}
    </ol>
  )
}
