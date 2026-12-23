import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { runName, runWorkflowLine } from '../../lib/runName'
import { RelativeTime, RouteLink, StatusIcon, Tip } from '../../ui'
import { Group } from '../settings/Sheet'
import { flaggedRuns, type Tried } from './effect'
import { EffectStrip } from './EffectStrip'
import type { Trying } from './useTried'

const MOST = 10

const Strip = ({ tried }: { tried: Tried }) =>
  tried.counts.length === 0 ? null : (
    <Tip
      tip={`The last ${plural(tried.counts.length, 'finished run')}, the newest at the right. Filled: it is flagged. Outlined: it could not be judged.`}
    >
      <EffectStrip runs={tried.runs} counts={tried.counts} now={tried.now} label={tried.text} />
    </Tip>
  )

const Sentence = ({ tried }: { tried: Tried }) => (
  <>
    {tried.text}
    {tried.note ? <span className="muted">, {tried.note}</span> : null}
  </>
)

/** What a rule says about the last runs, as a strip with a sentence under it. */
export const TriedBox = ({ tried, asking }: Trying) => (
  <div className="fx-box" aria-busy={asking}>
    <Strip tried={tried} />
    <p className="fx-line" role="status">
      <Sentence tried={tried} />
    </p>
  </div>
)

/** The same between a form and the bar that saves it, in view while the form scrolls; `plain` is for what never flags a run, and has no strip. */
export const TriedBand = ({ tried, asking, plain = false }: Trying & { plain?: boolean }) => (
  <div className="st-foot al-band" aria-busy={asking}>
    <div className="st-foot-grid">
      <div className="st-foot-row">
        <p className="st-foot-state" role="status">
          <Sentence tried={tried} />
        </p>
        {plain ? null : <Strip tried={tried} />}
      </div>
    </div>
  </div>
)

/** The runs that a rule flags, or that a draft of it would flag, each a way to the run itself. */
export const FlaggedRuns = ({ tried }: { tried: Tried }) => {
  const now = useNow(60_000)
  const all = flaggedRuns(tried)
  const more = all.length - MOST
  const repos = new Set(tried.runs.map((r) => r.repo)).size
  if (all.length === 0) return null
  return (
    <Group title={tried.now || tried.examples.length > 0 ? 'Runs it would flag' : 'Runs it flags'}>
      <ul className="al-runs">
        {all.slice(0, MOST).map(({ run, found, place }) => (
          <li key={`${run.repo}#${run.id}#${run.attempt}`} className="al-run">
            <StatusIcon status={run.status} conclusion={run.conclusion} size={14} />
            <span className="al-run-name">
              <RouteLink className="row-link" to={runHref(run)}>
                {runName(run)}
              </RouteLink>
              <span className="al-sub">
                {[
                  place,
                  runWorkflowLine(run),
                  repos > 1 ? run.repo : '',
                  found > 1 ? `${found} findings` : '',
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            </span>
            <span className="al-run-at">
              <RelativeTime at={run.created_at} now={now} />
            </span>
          </li>
        ))}
        {more > 0 ? <li className="al-run al-sub">And {plural(more, 'older run')}.</li> : null}
      </ul>
    </Group>
  )
}
