import { useState } from 'react'
import {
  fieldOf,
  instantOf,
  ranges,
  rangeLabel,
  setTimeRange,
  timeLabel,
  timeShort,
  useTimeRange,
  type TimeRange,
} from '../app/range'
import { pageTime } from '../lib/now'
import { usePrefs } from '../lib/prefs'
import { Button, Icon, ListOption, Popover, TextField } from '../ui'

const Panel = ({ time, close }: { time: TimeRange; close: () => void }) => {
  const { timezone } = usePrefs()
  const [from, setFrom] = useState(() =>
    fieldOf(time.kind === 'custom' ? Date.parse(time.from) : pageTime() - 3_600_000, timezone),
  )
  const [to, setTo] = useState(() =>
    fieldOf(time.kind === 'custom' ? Date.parse(time.to) : pageTime(), timezone),
  )
  const a = instantOf(from, timezone)
  const b = instantOf(to, timezone)
  const valid = Number.isFinite(a) && Number.isFinite(b) && a < b
  return (
    <div className="range-panel">
      <ul className="range-presets" aria-label="Time range presets">
        {ranges.map((r) => {
          const on = time.kind === 'preset' && time.preset === r
          return (
            <li key={r}>
              <ListOption
                selected={on}
                onClick={() => {
                  setTimeRange({ kind: 'preset', preset: r })
                  close()
                }}
              >
                {rangeLabel[r]}
              </ListOption>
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
        <p className="range-title">Custom range{timezone === 'local' ? '' : `, ${timezone}`}</p>
        <TextField label="From" type="datetime-local" value={from} onChange={setFrom} />
        <TextField
          label="To"
          type="datetime-local"
          value={to}
          onChange={setTo}
          error={valid ? undefined : 'The start must be before the end.'}
        />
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
      triggerName={`Time range ${timeShort(time)}`}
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
