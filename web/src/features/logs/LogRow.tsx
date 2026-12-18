import { href } from '../../app/route'
import { Badge, Icon, LinkButton, type Tone } from '../../ui'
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
    <li className={open ? 'log-row is-open' : 'log-row'} data-level={line.level}>
      <button type="button" className="log-head" aria-expanded={open} onClick={onToggle}>
        <Icon name={open ? 'chevron-down' : 'chevron-right'} size={12} />
        <span className="log-time mono muted">{timeOfDay(Date.parse(line.t), true)}</span>
        <Badge tone={tone[line.level]}>{line.level}</Badge>
        <span className="log-crumb mono muted" title={crumb}>
          {crumb}
        </span>
        <span className="log-text mono" title={head}>
          {head}
          {more > 0 ? <span className="muted"> (+{more} lines)</span> : null}
        </span>
      </button>
      {open ? (
        <div className="log-detail">
          <pre className="log-full mono">{line.text}</pre>
          <div className="log-chips">
            <span className="log-chip">{line.repo}</span>
            <span className="log-chip">{line.workflow}</span>
            <span className="log-chip">{line.job}</span>
            <span className="log-chip">{line.step}</span>
            <span className="log-chip mono">run {line.run_id}</span>
            <LinkButton href={run} icon="arrow-right">
              Open run
            </LinkButton>
          </div>
        </div>
      ) : null}
    </li>
  )
}
