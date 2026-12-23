import { href } from '../../app/route'
import { dayLabel } from '../../lib/chart/chartKit'
import { getPrefs } from '../../lib/prefs'
import { nameOf } from '../../lib/repo'
import { Badge, ChipList, Icon, LinkButton, Tooltip, type Tone } from '../../ui'
import { firstLine, readable, timeOfDay } from './derive'
import type { LogLevel, LogLine } from './types'

/** The tone of a line's level as a badge. */
export const levelTone: Record<LogLevel, Tone> = { info: 'neutral', warn: 'warn', error: 'danger' }

/** The address of the job a line came from. */
export const runOf = (line: LogLine): string =>
  href({
    name: 'run',
    repo: line.repo,
    id: line.run_id,
    attempt: line.attempt,
    ...(line.job_id === undefined ? {} : { job: line.job_id }),
  })

/** A line is placed by its job and step or, in a `fleet`, by its repository and job; the tooltip has all three. `dated` puts the day before the clock. */
export type LogRowProps = {
  line: LogLine
  open: boolean
  onToggle: () => void
  fleet?: boolean
  dated?: boolean
}

export const LogRow = ({ line, open, onToggle, fleet = false, dated = false }: LogRowProps) => {
  const { head, more } = firstLine(readable(line.text))
  const crumb = `${line.repo} / ${line.job} / ${line.step}`
  const at = Date.parse(line.t)
  const clock = timeOfDay(at, true)
  return (
    <li
      className={open ? 'lg-row is-open' : 'lg-row'}
      data-level={line.level}
      data-context={runOf(line)}
      data-context-text={line.text}
    >
      <Tooltip title={head} description={crumb} disabled={open}>
        {(bind) => (
          <button
            type="button"
            {...bind}
            className={dated ? 'lg-head is-dated' : 'lg-head'}
            aria-expanded={open}
            onClick={onToggle}
          >
            <Icon name={open ? 'chevron-down' : 'chevron-right'} size={12} />
            <span className="lg-time mono muted">
              {dated ? `${dayLabel(at, getPrefs().timezone)} ${clock}` : clock}
            </span>
            <Badge tone={levelTone[line.level]}>{line.level}</Badge>
            <span className="lg-crumb mono muted">
              {fleet ? `${nameOf(line.repo)} / ${line.job}` : `${line.job} / ${line.step}`}
            </span>
            <span className="lg-text mono">
              <span className="lg-first truncate">{head}</span>
              {more > 0 ? <span className="lg-more muted">(+{more} lines)</span> : null}
            </span>
          </button>
        )}
      </Tooltip>
      {open ? (
        <div className="lg-detail">
          <pre className="lg-full mono">{line.text}</pre>
          <div className="lg-chips">
            <ChipList values={[line.repo, line.workflow, line.job, line.step, `run ${line.run_id}`]} />
            <LinkButton href={runOf(line)} icon="arrow-right">
              Open run
            </LinkButton>
          </div>
        </div>
      ) : null}
    </li>
  )
}
