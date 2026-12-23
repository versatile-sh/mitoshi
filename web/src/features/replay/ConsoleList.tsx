import { useMemo, useState } from 'react'
import { count } from '../../lib/format'
import { ms, oneLine } from '../e2e/derive'
import { TermText } from '../e2e/parts'
import { Empty, Icon, Note, Segmented, type IconName } from '../../ui'
import { More } from './More'
import { Rows } from './Rows'
import type { Line, LineLevel, Replay } from './types'
import { cutText, lackText } from './words'

const sign: Partial<Record<LineLevel, IconName>> = { error: 'x', warn: 'alert' }

const levelName: Record<LineLevel, string> = {
  error: 'Error',
  warn: 'Warning',
  info: 'Info',
  debug: 'Debug',
  log: 'Log',
}

type Shown = 'all' | 'errors'

const bad = (l: Line): boolean => l.level === 'error' || l.level === 'warn'

export type ListProps = { replay: Replay; now: number; onSeek: (ms: number) => void }

/** The messages of the page and of the test in the order of time; those after the present moment are quiet, and one that is chosen moves the replay to its moment and is there in full. */
export const ConsoleList = ({ replay, now, onSeek }: ListProps) => {
  const { console: all } = replay
  const [shown, setShown] = useState<Shown>('all')
  const [picked, setPicked] = useState<Line | null>(null)
  const errors = useMemo(() => all.filter(bad), [all])
  const lines = shown === 'errors' ? errors : all
  if (all.length === 0)
    return (
      <Empty title={replay.missing.includes('console') ? 'No console here' : 'Nothing in the console'}>
        {replay.missing.includes('console')
          ? lackText('console', replay.tool)
          : 'The page and the test printed no message.'}
      </Empty>
    )
  const later = lines.findIndex((l) => l.at_ms > now)
  const present = later === -1 ? lines.length : later
  return (
    <div className="replay-list">
      {errors.length > 0 && errors.length < all.length ? (
        <div className="replay-tools">
          <Segmented
            label="Messages"
            value={shown}
            options={[
              { value: 'all', label: `All ${count(all.length)}` },
              { value: 'errors', label: `Problems ${count(errors.length)}` },
            ]}
            onChange={setShown}
          />
        </div>
      ) : null}
      {replay.cut.includes('console') ? <Note icon="info">{cutText('console', all.length)}</Note> : null}
      <Rows
        label="Messages of the console"
        items={lines}
        picked={picked ? lines.indexOf(picked) : -1}
        seen={Math.max(0, present - 1)}
        now={later}
        rowClass={(l, i) => `replay-message is-${l.level}${i >= present ? ' is-later' : ''}`}
        onPick={(i) => {
          const l = lines[i]
          if (!l) return
          setPicked(l)
          onSeek(l.at_ms)
        }}
      >
        {(l) => (
          <>
            <span className="replay-sign" aria-hidden>
              {sign[l.level] ? <Icon name={sign[l.level] ?? 'info'} size={14} /> : null}
            </span>
            <span className="replay-text mono">
              <span className="visually-hidden">{levelName[l.level]}: </span>
              {oneLine(l.text)}
            </span>
            <span className="replay-time">{ms(l.at_ms)}</span>
          </>
        )}
      </Rows>
      {picked ? (
        <More title={levelName[picked.level]} text={picked.text} onClose={() => setPicked(null)}>
          <p className="replay-more-text mono">
            <TermText>{picked.text}</TermText>
          </p>
          <p className="muted replay-more-where">
            {[
              picked.uncaught ? 'Nothing caught this error' : '',
              picked.test ? 'Printed by the test' : '',
              picked.where,
            ]
              .filter(Boolean)
              .join(' · ')}
          </p>
        </More>
      ) : null}
    </div>
  )
}
