import { useId } from 'react'
import { CopyButton, Icon, Stat, StatGrid } from '../../ui'
import { samplerPrompt } from '../prs/samplerPrompt'
import { SAMPLER_DOCS } from './RunStats'

const MISSING = ['CPU', 'memory', 'disk I/O wait', 'pressure']

const GHOSTS: { id: string; title: string; value: string; sub: string }[] = [
  { id: 'ghost-cpu', title: 'CPU avg / p95', value: '00%', sub: 'p95 00%' },
  { id: 'ghost-memory', title: 'Memory peak', value: '00 GB', sub: '00% of runner memory' },
  { id: 'ghost-disk', title: 'Disk I/O wait', value: '0.0%', sub: 'Average over all samples' },
  { id: 'ghost-pressure', title: 'Pressure', value: '00%', sub: 'worst: cpu' },
]

/** The runner resource panel as dimmed placeholders under one card that says why it is empty and copies a prompt for an AI agent to add the sampler. */
export const LockedResources = ({ repo }: { repo: string }) => {
  const titleId = useId()
  return (
    <div className="run-res-locked">
      <div className="run-res-ghost" aria-hidden inert>
        <StatGrid>
          {GHOSTS.map((g) => (
            <Stat key={g.id} id={g.id} title={g.title} info="" value={g.value} sub={g.sub} />
          ))}
        </StatGrid>
      </div>
      <div className="run-res-lock" role="group" aria-labelledby={titleId}>
        <p id={titleId} className="run-res-title">
          <Icon name="info" size={14} />
          Runner resources unavailable
        </p>
        <p className="run-res-why">
          No job of this run ran the sampler step, so CPU, memory, disk and pressure were not measured.
        </p>
        <div className="run-res-actions">
          <CopyButton
            text={() => samplerPrompt(repo, MISSING)}
            subject="sampler setup for AI"
            label="Copy for AI"
          />
          <a className="run-res-docs" href={SAMPLER_DOCS} target="_blank" rel="noreferrer noopener">
            How to add it
          </a>
        </div>
      </div>
    </div>
  )
}
