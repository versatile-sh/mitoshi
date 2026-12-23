import { duration } from '../../lib/format'
import { useElapsed, type Timed } from './elapsed'

/** The time of a run or a job, which counts on while it goes; a dash for one that took none. */
export const Took = ({ of }: { of: Timed }) => {
  const seconds = useElapsed(of)
  return seconds > 0 ? duration(seconds) : '–'
}
