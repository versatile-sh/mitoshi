import { useCallback, useState } from 'react'
import { Swatch } from './ChartTip'

export type LegendEntry = {
  key: string
  label: string
  color: string
  as: Swatch
  total?: string | undefined
  tip?: string | undefined
}

export type Switched = { off: ReadonlySet<string>; toggle: (key: string) => void }

const NONE: ReadonlySet<string> = new Set()

/** Which entries of a legend are switched off; switching the last one off brings all of them back. */
export const useSwitched = (keys: readonly string[]): Switched => {
  const [off, setOff] = useState(NONE)
  const all = keys.length
  const toggle = useCallback(
    (key: string) =>
      setOff((now) => {
        const next = new Set(now)
        if (!next.delete(key)) next.add(key)
        return next.size >= all ? NONE : next
      }),
    [all],
  )
  return { off, toggle }
}

/** The names of what a chart draws, each a switch that takes its mark off the plot and puts it back. */
export const Legend = ({
  label,
  entries,
  off,
  toggle,
}: { label: string; entries: LegendEntry[] } & Switched) => (
  <ul className="ch-legend" aria-label={`${label}, legend`}>
    {entries.map((e) => (
      <li key={e.key}>
        <button type="button" className="ch-key" aria-pressed={!off.has(e.key)} onClick={() => toggle(e.key)}>
          <Swatch color={e.color} as={e.as} />
          {e.label}
          {e.total ? <span className="ch-key-total mono">{e.total}</span> : null}
        </button>
      </li>
    ))}
  </ul>
)
