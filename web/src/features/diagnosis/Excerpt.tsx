import { excerptOf } from './derive'
import type { Failure } from './types'
import './diagnosis.css'

const MOST_LINES = 12

/** The log lines around a failure, whole: they wrap, so they never scroll by themselves. */
export const Excerpt = ({ f }: { f: Failure }) => {
  const { lines, focus } = excerptOf(f, MOST_LINES)
  if (lines.length === 0) return null
  return (
    <pre className="excerpt is-whole" aria-label="Log lines at the failure">
      {lines.map((line, i) => (
        <code key={`${i}-${line}`} className={i === focus ? 'ex-line is-focus' : 'ex-line'}>
          {line || ' '}
        </code>
      ))}
    </pre>
  )
}
