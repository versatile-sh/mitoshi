import { timeQuery, useTimeRange } from '../../app/range'
import { useVariables } from '../../app/variables'
import { count } from '../../lib/format'
import { toProblem } from '../../lib/problem'
import { Button } from '../../ui'
import { useActiveOrg } from '../workspace/org'
import { pausedLine } from './budget'
import { READ_AT_ONCE, useReadRunsMutation } from './readRuns'
import { useHalt } from './useHalt'
import './readMore.css'

/** `read` of `total` runs were read, `reading` of the others are on their way; `verb` names what reading them means here. */
export type ReadMoreProps = {
  read: number
  total: number
  reading: number
  noun: string
  verb: { done: string; doing: string; ask: string }
  failed?: boolean
}

/** The sentence that says how much of the window a page covers. */
export const coverageText = ({
  read,
  total,
  noun,
  verb,
}: Pick<ReadMoreProps, 'read' | 'total' | 'noun' | 'verb'>): string => {
  const runs = total === 1 ? `${noun} run` : `${noun} runs`
  if (total === 0) return `No ${noun} runs in the range.`
  return read >= total
    ? `All ${count(total)} ${runs} ${verb.done}.`
    : `${count(read)} of ${count(total)} ${runs} ${verb.done}.`
}

/** How much of the window was read, with the button that reads a few more runs: they cost GitHub requests, so only a person asks for them. */
export const ReadMore = ({ read, total, reading, noun, verb, failed = false }: ReadMoreProps) => {
  const time = useTimeRange()
  const org = useActiveOrg()
  const { repo: picked } = useVariables()
  const { halt } = useHalt()
  const [ask, asked] = useReadRunsMutation()
  const only = picked.length === 1 ? picked[0] : undefined
  const left = total - read - reading
  const busy = reading > 0 || asked.isLoading
  const stopped = halt?.kind === 'rate_limit' ? halt : null
  return (
    <div className="read-more">
      <p role="status">
        {coverageText({ read, total, noun, verb })}
        {stopped && left > 0 ? ` ${pausedLine(stopped)}` : ''}
        {asked.isError ? ` ${toProblem(asked.error).title}.` : ''}
      </p>
      {busy ? (
        <Button icon="refresh" className="is-spinning" disabled>
          {reading > 0 ? `${verb.doing} ${reading}` : `${verb.doing}…`}
        </Button>
      ) : left > 0 ? (
        <Button
          icon="download"
          disabled={stopped !== null}
          onClick={() =>
            void ask({
              ...timeQuery(time),
              org,
              ...(only ? { repo: only } : {}),
              ...(failed ? { failed: 'true' as const } : {}),
            })
          }
        >
          {`${verb.ask} ${Math.min(left, READ_AT_ONCE)} more`}
        </Button>
      ) : null}
    </div>
  )
}
