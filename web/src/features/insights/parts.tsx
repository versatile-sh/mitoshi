import { useClipboard } from '../../lib/clipboard'
import type { Finding } from '../../model/types'
import { Badge, Button, Tip } from '../../ui'
import { detailsOf } from '../run/insight'
import { CONFIDENCE_MEANING, type Fix } from './explain'
import './insights.css'

/** A copyable starting-point snippet with the one line that says how to adapt it. */
export const FixBlock = ({ fix }: { fix: Fix }) => {
  const [copied, copy] = useClipboard()
  return (
    <figure className="fix">
      <figcaption className="fix-head">
        <span className="fix-note">{fix.note}</span>
        <Button
          variant="ghost"
          icon={copied ? 'check' : 'copy'}
          aria-label={copied ? 'Snippet copied' : 'Copy the snippet'}
          onClick={() => void copy(fix.code)}
        >
          {copied ? 'Copied' : 'Copy'}
        </Button>
      </figcaption>
      <pre className="fix-code" tabIndex={0} aria-label={`${fix.lang} snippet`}>
        <code>{fix.code}</code>
      </pre>
    </figure>
  )
}

const label: Record<string, string> = {
  high: 'High confidence',
  medium: 'Medium confidence',
  low: 'Low confidence',
}

/** The confidence of a finding, with the rule that raised it and what it was compared with on hover and focus. */
export const ConfidenceBadge = ({
  confidence,
  rule,
  vs,
}: {
  confidence: string
  rule?: string
  vs?: string
}) => {
  if (!label[confidence]) return null
  return (
    <Tip
      placement="below"
      align="start"
      tip={
        <span className="conf-tip">
          {rule ? (
            <span>
              <b>Rule</b> {rule}
            </span>
          ) : null}
          {vs ? (
            <span>
              <b>Compared with</b> {vs}
            </span>
          ) : null}
          <span>{CONFIDENCE_MEANING}</span>
        </span>
      }
    >
      <Badge tone={confidence === 'high' ? 'ok' : 'neutral'}>{label[confidence]}</Badge>
    </Tip>
  )
}

/** The numbers behind a finding as label and value pairs; `limit` keeps the first few and the rest stay in details. */
export const Facts = ({ f, limit = 4 }: { f: Finding; limit?: number }) => {
  const all = detailsOf(f)
  const shown = all.slice(0, limit)
  const rest = all.slice(limit)
  return (
    <>
      <ul className="facts">
        {shown.map((d) => (
          <li key={d.key}>
            <span className="muted">{d.label}</span>
            <span className="mono">{d.value}</span>
          </li>
        ))}
      </ul>
      {rest.length > 0 ? (
        <details className="insight-details">
          <summary>{rest.length} more measurements</summary>
          <dl>
            {rest.map((d) => (
              <div key={d.key}>
                <dt>{d.label}</dt>
                <dd className="mono">{d.value}</dd>
              </div>
            ))}
          </dl>
        </details>
      ) : null}
    </>
  )
}
