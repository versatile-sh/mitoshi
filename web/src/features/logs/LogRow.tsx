import { href } from '../../app/route'
import { Badge, ChipList, Icon, LinkButton, Tooltip, type Tone } from '../../ui'
import { firstLine, timeOfDay } from './derive'
import type { LogLevel, LogLine } from './types'

const tone: Record<LogLevel, Tone> = { info: 'neutral', warn: 'warn', error: 'danger' }

export const LogRow = ({ line, open, onToggle }: { line: LogLine; open: boolean; onToggle: () => void }) => {
  const { head, more } = firstLine(line.text)
  const crumb = `${line.repo} / ${line.job} / ${line.step}`
  const run = href({
    name: 'run',
    repo: line.repo,
    id: line.run_id,
    attempt: line.attempt,
    ...(line.job_id === undefined ? {} : { job: line.job_id }),
  })
  return (
    <li className={open ? 'lg-row is-open' : 'lg-row'} data-level={line.level}>
      <Tooltip title={head} description={crumb} disabled={open}>
        {(bind) => (
          <button type="button" {...bind} className="lg-head" aria-expanded={open} onClick={onToggle}>
            <Icon name={open ? 'chevron-down' : 'chevron-right'} size={12} />
            <span className="lg-time mono muted">{timeOfDay(Date.parse(line.t), true)}</span>
            <Badge tone={tone[line.level]}>{line.level}</Badge>
            <span className="lg-crumb mono muted">{crumb}</span>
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
            <LinkButton href={run} icon="arrow-right">
              Open run
            </LinkButton>
          </div>
        </div>
      ) : null}
    </li>
  )
}
