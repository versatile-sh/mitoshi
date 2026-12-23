import { useMemo } from 'react'
import { TimeSeries, type Series } from '../../lib/chart'
import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { colorsOf, REST_COLOR } from '../performance/colors'
import type { Frame } from './derive'
import { durationLines, earlierLines, nameOfLine, usualText, type Earlier, type NameOf } from './durations'

type DurationByWorkflowProps = {
  frame: Frame
  runs: readonly RunSummary[]
  before?: Earlier | undefined
  nameOf?: NameOf | undefined
}

const seriesOf = ({ frame, runs, before, nameOf }: DurationByWorkflowProps): Series[] => {
  const { own, rest } = durationLines(runs, frame.buckets, nameOf)
  const names = own.map((line) => nameOfLine(line).label)
  const colors = colorsOf(names)
  const past = before ? earlierLines(names, before, frame.buckets, nameOf) : []
  const lines = own.map((line, i): Series => {
    const { label } = nameOfLine(line)
    return {
      key: label,
      label,
      tip: usualText(line, past[i]),
      color: colors.get(label) ?? REST_COLOR,
      values: line.values,
    }
  })
  const others: Series[] = rest
    ? [{ key: 'others/', tip: usualText(rest), ...nameOfLine(rest), color: REST_COLOR, values: rest.values }]
    : []
  const dotted = past.map((line): Series => {
    const { label } = nameOfLine(line)
    return {
      key: `${label}/before`,
      of: label,
      label: `${label}, previous period`,
      color: colors.get(label) ?? REST_COLOR,
      values: line.values,
      before: true,
    }
  })
  return [...lines, ...others, ...dotted]
}

/** How long the runs of each interval usually took, workflow by workflow: a line for each of those that ran most and a grey one for the others. `nameOf` tells the workflows of several repositories apart. */
export const DurationByWorkflow = ({ frame, runs, before, nameOf }: DurationByWorkflowProps) => {
  const series = useMemo(() => seriesOf({ frame, runs, before, nameOf }), [frame, runs, before, nameOf])
  return (
    <TimeSeries
      label="Usual duration of the runs per interval, by workflow"
      axis={frame}
      size={frame.sizeMs}
      series={series}
      form="line"
      kind="seconds"
      named
      note={(i) => {
        const b = frame.buckets[i]
        if (!b) return null
        if (b.runs === 0) return 'No run in this interval'
        return b.finished === 0
          ? 'No run passed or failed in this interval'
          : `${plural(b.finished, 'run')} passed or failed`
      }}
    />
  )
}
