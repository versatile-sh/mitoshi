import { ErrorBlock } from '../e2e/ErrorBlock'
import { Button, Empty } from '../../ui'
import type { Replay } from './types'

const block = (message: string) => ({ message, stack: '', snippet: '', file: '', line: 0 })

const Log = ({ lines }: { lines: readonly string[] }) => (
  <section className="replay-log">
    <h3 className="replay-more-title">What the tool did</h3>
    <ol className="replay-log-lines mono">
      {lines.map((l, i) => (
        <li key={i}>{l}</li>
      ))}
    </ol>
  </section>
)

/** Why a step failed, in full, with the log of the tool; for a step that did not fail, its log and the way to the one that did. */
export const ErrorView = ({
  replay,
  step,
  onStep,
}: {
  replay: Replay
  step: number
  onStep: (step: number) => void
}) => {
  const s = replay.steps[step - 1]
  const { failed, errors } = replay
  const others = errors.filter((e) => e !== s?.error)
  const elsewhere = failed > 0 && failed !== step
  if (!s?.error && !elsewhere && errors.length === 0 && !s?.log.length)
    return <Empty title="No error">Every step of this attempt went well.</Empty>
  return (
    <div className="replay-errors">
      {s?.error ? <ErrorBlock key={step} error={block(s.error)} /> : null}
      {elsewhere ? (
        <p className="replay-elsewhere">
          <span>{s?.error ? 'The test broke at another step.' : 'This step did not fail.'}</span>
          <Button onClick={() => onStep(failed)}>Go to the failed step</Button>
        </p>
      ) : null}
      {(s?.error ? [] : others).map((e, i) => (
        <ErrorBlock key={i} error={block(e)} />
      ))}
      {s && s.log.length > 0 ? <Log lines={s.log} /> : null}
    </div>
  )
}
