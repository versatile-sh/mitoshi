import { useMemo } from 'react'
import { ms } from '../e2e/derive'
import { Empty, Icon } from '../../ui'
import { levelsOf } from './model'
import { Rows } from './Rows'
import type { Replay, Step } from './types'
import { lackText } from './words'

const DEEPEST = 6

const took = (s: Step): string => (s.open ? 'not ended' : ms(s.end_ms - s.start_ms))

/** Every step of a recording in order, as deep as its groups; the one on screen is chosen and in sight. */
export const Steps = ({
  replay,
  step,
  onStep,
}: {
  replay: Replay
  step: number
  onStep: (step: number) => void
}) => {
  const levels = useMemo(() => levelsOf(replay.steps), [replay.steps])
  if (replay.steps.length === 0) return <Empty title="No steps here">{lackText('steps', replay.tool)}</Empty>
  return (
    <Rows
      label="Steps of the test"
      items={replay.steps}
      picked={step - 1}
      onPick={(i) => onStep(i + 1)}
      rowClass={(s) =>
        ['replay-act', s.kind === 'group' || s.kind === 'hook' ? 'is-group' : '', s.error ? 'is-failed' : '']
          .filter(Boolean)
          .join(' ')
      }
    >
      {(s, i) => (
        <>
          <span
            className="replay-act-sign"
            style={{ ['--level' as string]: Math.min(DEEPEST, levels[i] ?? 0) }}
            aria-hidden
          >
            {s.error ? <Icon name="x" size={14} /> : null}
          </span>
          <span className="replay-act-name">
            {s.error ? <span className="visually-hidden">Failed: </span> : null}
            {s.target ? `${s.name} ` : s.name}
          </span>
          {s.target ? <span className="replay-act-target mono">{s.target}</span> : null}
          <span className="replay-act-time">{took(s)}</span>
        </>
      )}
    </Rows>
  )
}
