import { plural } from '../../lib/format'
import { runName, runWorkflowLine } from '../../lib/runName'
import { Badge, RelativeTime } from '../../ui'
import { shortKey } from '../fleet/pick'
import type { PickItem } from '../fleet/PickList'
import { saidOf } from './FailedRuns'
import {
  causeName,
  failKindLabel,
  failKindTone,
  runKey,
  type CauseRow,
  type FailedRow,
  type FailKind,
} from './fleetCauses'

const kindMark = (kind: FailKind) => <Badge tone={failKindTone[kind]}>{failKindLabel[kind]}</Badge>

/** What names a cause in the address. */
export const causeKey = (c: CauseRow): string => shortKey(c.id)

/** What names a failed run in the address. */
export const failedKey = (r: FailedRow): string => shortKey(runKey(r))

/** A cause as a row of the list that opens it beside itself. */
export const causeItem = (c: CauseRow, now: number): PickItem => ({
  key: causeKey(c),
  title: causeName(c.cause),
  mark: kindMark(c.kind),
  figures: (
    <>
      <b>{plural(c.rows.length, 'run')}</b>
      {c.rows[0] ? <RelativeTime at={c.rows[0].at} now={now} /> : null}
    </>
  ),
})

/** A failed run as a row of the list that opens it beside itself. */
export const runItem = (row: FailedRow, now: number): PickItem => ({
  key: failedKey(row),
  title: runName(row.run),
  note: saidOf(row),
  mark: kindMark(row.kind),
  figures: (
    <>
      <span className="clip">{runWorkflowLine(row.run)}</span>
      <RelativeTime at={row.at} now={now} />
    </>
  ),
})
