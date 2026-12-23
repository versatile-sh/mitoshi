import { Icon } from '../../ui'
import type { Failure } from '../diagnosis/types'
import './findings.css'

/** The mark of a failure, the same in every list: a cross, or a slash when somebody or something stopped the job. */
export const FailureMark = ({ f }: { f: Failure }) =>
  f.kind === 'cancelled' ? (
    <Icon name="slash" size={14} className="finding-mark" />
  ) : (
    <Icon name="x" size={14} className="finding-mark is-failed" />
  )
