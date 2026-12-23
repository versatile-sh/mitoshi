import type { ReactNode } from 'react'
import { bytes, duration, microUsd, pct, plural } from '../../lib/format'
import { Badge, Icon, Meter, RepoName, Td } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { verdictText, type SizedJob } from './runners'

const CENT = 10_000

const unknown = <span className="muted">not known</span>
const same = <span className="muted">the same</span>

type ShareProps = { of: string; value: number; tone: 'accent' | 'warn' | 'danger'; what: string }

const Share = ({ of, value, tone, what }: ShareProps) => (
  <span className="tn-used">
    <Meter value={value} label={`${what} of ${of}`} tone={tone} />
    <span className="mono">{pct(value)}</span>
  </span>
)

const afterOf = (j: SizedJob): ReactNode => {
  if (!j.class) return unknown
  if (Math.abs(j.afterS - j.durationS) < 1) return same
  return <span className="mono">{duration(j.afterS)}</span>
}

const billOf = ({ monthCostMicros: micros }: SizedJob): ReactNode => {
  if (micros === null) return unknown
  if (Math.abs(micros) < CENT) return same
  return (
    <span>
      <span className="mono">{microUsd(Math.abs(micros))}</span> {micros > 0 ? 'less' : 'more'}
    </span>
  )
}

type WhenProps = { children: ReactNode; what: string; unit: string; shown: boolean }

const When = ({ children, what, unit, shown }: WhenProps) => (
  <Td className={shown ? 'col-num' : 'col-num is-none'} label={what} unit={unit}>
    {shown ? children : null}
  </Td>
)

/** One job of the runner sizes: only a row with a better runner says what the move changes. */
export const SizedRow = ({ j }: { j: SizedJob }) => {
  const v = verdictText(j)
  const u = j.usage
  const moves = v.to !== ''
  return (
    <tr>
      <Td className="col-main">
        <span className="pf-pair">
          <ClipText className="dt-name" tip={`${j.job}, ${j.workflow} of ${j.repo}`}>
            {j.job}
          </ClipText>
          <span className="pf-sub clip">
            <RepoName repo={j.repo} /> · {j.workflow}
          </span>
        </span>
      </Td>
      <Td className="col-text col-lead" label="Runner">
        <span className="tn-move">
          <ClipText
            className="mono"
            tip={
              u
                ? `${j.runner}: ${plural(u.cores, 'core')} and ${bytes(u.memTotal)}, as measured`
                : j.runner || 'Unknown'
            }
          >
            {j.runner || 'Unknown'}
          </ClipText>
          {moves ? (
            <>
              <Icon name="arrow-right" size={12} label="better" />
              <ClipText className={j.class ? 'mono' : ''}>{v.to}</ClipText>
            </>
          ) : null}
        </span>
      </Td>
      <Td className={u ? '' : 'is-none'} label="CPU" unit="CPU">
        {u ? (
          <Share
            of={j.job}
            what="CPU"
            value={u.cpuP95Pct}
            tone={j.verdict === 'larger' ? 'warn' : 'accent'}
          />
        ) : null}
      </Td>
      <Td className={u ? '' : 'is-none'} label="Memory" unit="memory">
        {u ? (
          <Share
            of={j.job}
            what="memory"
            value={u.memPeakPct}
            tone={j.verdict === 'memory' ? 'danger' : 'accent'}
          />
        ) : null}
      </Td>
      <Td className="col-text col-lead" label="Fit">
        {u ? (
          <Badge tone={v.tone} title={v.why}>
            {v.fit}
          </Badge>
        ) : (
          <span className="muted">{v.fit}</span>
        )}
      </Td>
      <Td className="col-num mono" label="Time" unit={moves ? 'today' : undefined}>
        {duration(j.durationS)}
      </Td>
      <When what="After" unit="after" shown={moves}>
        {afterOf(j)}
      </When>
      <When what="30 days" unit="in 30 days" shown={moves}>
        {billOf(j)}
      </When>
    </tr>
  )
}
