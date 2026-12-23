import { plural } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { Icon } from '../../ui'
import { inRun } from '../context/target'
import type { Annotation } from '../diagnosis/types'

/** The `file:line` of an annotation, or none when it is not tied to a file. */
export const where = (a: Annotation): string => {
  if (!a.path) return ''
  if (!a.start_line) return a.path
  return a.end_line && a.end_line > a.start_line
    ? `${a.path}:${a.start_line}-${a.end_line}`
    : `${a.path}:${a.start_line}`
}

const Place = ({ a }: { a: Annotation }) => {
  const label = where(a)
  const href = safeHref(a.url)
  if (!label) return null
  return href ? (
    <a className="note-where mono" href={href} target="_blank" rel="noreferrer noopener">
      {label}
    </a>
  ) : (
    <span className="note-where mono">{label}</span>
  )
}

/** The annotations of one job, worst level first as the provider returns them, each linking to its file at the run commit. */
export const JobNotes = ({ job, notes }: { job: number; notes: readonly Annotation[] }) => (
  <section className="job-notes" aria-label={`Annotations, ${plural(notes.length, 'annotation')}`}>
    <h3 className="job-notes-title">What the job said about itself</h3>
    <ul className="job-notes-list">
      {notes.map((a, i) => (
        <li
          key={i}
          className={`job-note is-${a.level}`}
          data-context={inRun({ job })}
          data-context-text={a.message}
        >
          <Icon name={a.level === 'notice' ? 'info' : 'alert'} size={14} label={a.level} />
          <div className="job-note-body">
            {a.title ? <strong className="job-note-title">{a.title}</strong> : null}
            <p className="job-note-msg">{a.message}</p>
            <Place a={a} />
          </div>
        </li>
      ))}
    </ul>
  </section>
)
