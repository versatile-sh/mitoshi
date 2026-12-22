import { linePaths, type LinePart } from './lines'
import './strip.css'

/** Many jobs as thin lines, each with the colours of its pieces; the picked one is drawn again on top, thick enough to find. */
export const JobLines = ({
  jobs,
  pitch,
  line,
  picked = -1,
}: {
  jobs: readonly (readonly LinePart[])[]
  pitch: number
  line: number
  picked?: number
}) => {
  const own = jobs[picked]
  return (
    <svg className="job-lines" height={jobs.length * pitch} strokeWidth={line} aria-hidden>
      {linePaths(jobs, pitch).map(([tone, d]) => (
        <path key={tone} className={`job-line is-${tone}`} d={d} />
      ))}
      {own ? (
        <g className="is-picked" transform={`translate(0 ${picked * pitch})`}>
          {linePaths([own], pitch).map(([tone, d]) => (
            <path key={tone} className={`job-line is-${tone}`} d={d} />
          ))}
        </g>
      ) : null}
    </svg>
  )
}
