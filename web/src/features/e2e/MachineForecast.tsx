import { useState } from 'react'
import { createPortal } from 'react-dom'
import { signedDuration } from '../../lib/format'
import { Badge, Button, Dialog, Table, Td, Th } from '../../ui'
import { ms } from './derive'
import {
  forecastText,
  howText,
  noForecastText,
  someChoices,
  type Forecast,
  type ForecastAnswer,
  type MachineChoice,
} from './forecast'

const Figure = ({ value, from }: { value: number; from: number | null }) => (
  <span className="mch-figure mono">
    <span>{ms(value)}</span>
    <span className="mch-change">
      {from === null ? null : signedDuration(Math.round((value - from) / 1000))}
    </span>
  </span>
)

const Choice = ({
  choice: c,
  forecast: f,
  share,
  ran = false,
}: {
  choice: MachineChoice
  forecast: Forecast
  share: (duration: number) => number
  ran?: boolean
}) => (
  <tr className={ran ? 'is-ran' : c.machines === f.best ? 'is-best' : undefined}>
    <Td>
      <span className="mch-number">
        <span className="mono">{c.machines}</span>
        {ran ? (
          <span className="mch-note">as it ran</span>
        ) : c.machines === f.best ? (
          <Badge tone="accent">Best</Badge>
        ) : null}
      </span>
    </Td>
    <Td className="mch-plot">
      <span className="mch-track" aria-hidden>
        <span
          className={share(c.duration_ms) > 1 ? 'mch-bar is-cut' : 'mch-bar'}
          style={{ inlineSize: `${100 * Math.min(1, share(c.duration_ms))}%` }}
        />
        <span className="mch-mark" style={{ insetInlineStart: `${100 * share(f.duration_ms)}%` }} />
      </span>
    </Td>
    <Td className="col-num">
      <Figure value={c.duration_ms} from={ran ? null : f.duration_ms} />
    </Td>
    <Td className="col-num">
      <Figure value={c.machine_ms} from={ran ? null : f.machine_ms} />
    </Td>
  </tr>
)

const MOST = 100

const Choices = ({ forecast: f }: { forecast: Forecast }) => {
  const [all, setAll] = useState(false)
  const most = someChoices(f, MOST)
  const shown = all ? most : someChoices(f)
  const longest = Math.max(f.duration_ms, ...f.choices.map((c) => c.duration_ms))
  const width = Math.min(longest, 3 * f.duration_ms)
  const share = (duration: number): number => duration / width
  return (
    <div className="mch-all">
      <Table label="The run on each number of machines" className="mch-table">
        <thead>
          <tr>
            <Th>Machines</Th>
            <th scope="col" className="mch-plot">
              <span className="visually-hidden">Drawn to scale</span>
            </th>
            <Th num>The run takes</Th>
            <Th num>Machine time</Th>
          </tr>
        </thead>
        <tbody>
          <Choice choice={f} forecast={f} share={share} ran />
          {shown.map((c) => (
            <Choice key={c.machines} choice={c} forecast={f} share={share} />
          ))}
        </tbody>
      </Table>
      {shown.length < most.length ? (
        <p className="mch-more">
          <Button onClick={() => setAll(true)}>
            {most.length < f.choices.length ? 'Show more numbers' : `Show all ${most.length} numbers`}
          </Button>
        </p>
      ) : null}
      {howText(f).map((line) => (
        <p key={line} className="mch-how">
          {line}
        </p>
      ))}
    </div>
  )
}

/** What another number of machines would change for a run: one sentence, and every number behind a button. */
export const MachineForecast = ({ answer }: { answer: ForecastAnswer | undefined }) => {
  const [open, setOpen] = useState(false)
  if (!answer) return null
  const f = answer.forecast
  if (!f) return <p className="mch is-absent">{noForecastText(answer.reason)}</p>
  return (
    <div className="mch">
      <p className="mch-text">{forecastText(f)}</p>
      <Button onClick={() => setOpen(true)}>Compare 1 to {f.choices.at(-1)?.machines} machines</Button>
      {createPortal(
        <Dialog open={open} onClose={() => setOpen(false)} title="Number of machines" size="wide">
          <Choices forecast={f} />
        </Dialog>,
        document.body,
      )}
    </div>
  )
}
