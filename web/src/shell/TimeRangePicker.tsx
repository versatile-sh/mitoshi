import { useState } from 'react'
import {
  ranges,
  rangeLabel,
  setTimeRange,
  timeLabel,
  timeShort,
  useTimeRange,
  type TimeRange,
} from '../app/range'
import { Button, Icon, Popover } from '../ui'

const p = (n: number): string => String(n).padStart(2, '0')

const local = (iso: string): string => {
  const d = new Date(iso)
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}

const Panel = ({ time, close }: { time: TimeRange; close: () => void }) => {
  const [from, setFrom] = useState(() =>
    local(time.kind === 'custom' ? time.from : new Date(Date.now() - 3_600_000).toISOString()),
  )
  const [to, setTo] = useState(() => local(time.kind === 'custom' ? time.to : new Date().toISOString()))
  const a = Date.parse(from)
  const b = Date.parse(to)
  const valid = Number.isFinite(a) && Number.isFinite(b) && a < b
  return (
    <div className="range-panel">
      <ul className="range-presets" aria-label="Time range presets">
        {ranges.map((r) => {
          const on = time.kind === 'preset' && time.preset === r
          return (
            <li key={r}>
              <button
                type="button"
                className={on ? 'range-option is-active' : 'range-option'}
                aria-pressed={on}
                onClick={() => {
                  setTimeRange({ kind: 'preset', preset: r })
                  close()
                }}
              >
                <span>{rangeLabel[r]}</span>
                {on ? <Icon name="check" size={14} /> : null}
              </button>
            </li>
          )
        })}
      </ul>
      <form
        className="range-custom"
        onSubmit={(e) => {
          e.preventDefault()
          if (!valid) return
          setTimeRange({ kind: 'custom', from: new Date(a).toISOString(), to: new Date(b).toISOString() })
          close()
        }}
      >
        <p className="range-title">Custom range</p>
        <label className="range-field">
          <span>From</span>
          <input type="datetime-local" value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="range-field">
          <span>To</span>
          <input type="datetime-local" value={to} onChange={(e) => setTo(e.target.value)} />
        </label>
        {valid ? null : <p className="range-error">The start must be before the end.</p>}
        <Button type="submit" variant="primary" disabled={!valid}>
          Apply range
        </Button>
      </form>
    </div>
  )
}

export const TimeRangePicker = () => {
  const time = useTimeRange()
  return (
    <Popover
      label="Time range"
      tip={timeLabel(time)}
      tipPlacement="below"
      placement="end"
      triggerClassName="topbar-btn"
      trigger={
        <>
          <Icon name="clock" />
          <span className="topbar-btn-text">{timeShort(time)}</span>
        </>
      }
    >
      {(close) => <Panel time={time} close={close} />}
    </Popover>
  )
}
