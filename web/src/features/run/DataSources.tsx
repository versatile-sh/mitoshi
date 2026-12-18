import type { RunView } from '../../model/types'
import { Icon, Tip } from '../../ui'

type Source = { id: 'jobs' | 'history' | 'samples'; has: string; missing: string }

const SOURCES: Source[] = [
  { id: 'jobs', has: 'job and step times', missing: 'without job data no step can be timed.' },
  {
    id: 'history',
    has: 'earlier runs to compare with',
    missing: 'without history there is no better or worse than before, and no regression insight.',
  },
  {
    id: 'samples',
    has: 'CPU, memory and disk readings from the runner',
    missing: 'CPU, memory and disk insights need the sampler step in the job.',
  },
]

export const presentSources = (view: RunView): Set<string> => {
  const present = new Set(view.analysis.coverage?.sources ?? [])
  if ((view.jobs ?? []).length > 0) present.add('jobs')
  if (view.has_samples) present.add('samples')
  return present
}

export const DataSources = ({ view }: { view: RunView }) => {
  const present = presentSources(view)
  const skipped = view.analysis.coverage?.skipped ?? []
  return (
    <Tip
      placement="below"
      align="end"
      tip={
        <span className="data-tip">
          <strong>What the analysis of this run is based on</strong>
          {SOURCES.map((s) => (
            <span key={s.id}>
              {present.has(s.id) ? `${s.id}: ${s.has}.` : `${s.id}: missing, ${s.missing}`}
            </span>
          ))}
          {skipped.length ? (
            <span>
              Not checked: {skipped.map((k) => k.reason).join('; ')}. A check that was skipped is not a clean
              result: it had no data to judge.
            </span>
          ) : null}
        </span>
      }
    >
      <span className="data-ind">
        <span className="data-label">Data</span>
        {SOURCES.map((s) => (
          <span key={s.id} className={`data-src${present.has(s.id) ? '' : ' is-missing'}`}>
            {s.id}
            <Icon name={present.has(s.id) ? 'check' : 'x'} size={12} />
          </span>
        ))}
      </span>
    </Tip>
  )
}
