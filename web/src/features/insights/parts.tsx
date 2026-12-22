import { Badge, CodeBlock, Tip } from '../../ui'
import { CONFIDENCE_MEANING, type Fix } from './explain'
import './insights.css'

/** A copyable starting-point snippet with the one line that says how to adapt it. */
export const FixBlock = ({ fix }: { fix: Fix }) => {
  return (
    <figure className="fix">
      <figcaption className="fix-note">{fix.note}</figcaption>
      <CodeBlock code={fix.code} label={`${fix.lang} snippet`} />
    </figure>
  )
}

const level: Record<string, string> = { high: 'High', medium: 'Medium', low: 'Low' }

type ConfidenceProps = { confidence: string; rule?: string; vs?: string }

const Told = ({ rule, vs }: Pick<ConfidenceProps, 'rule' | 'vs'>) => (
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
)

/** How sure a finding is, in one word, with the rule that raised it and what it was compared with on hover and focus. */
export const Confidence = ({ confidence, ...told }: ConfidenceProps) =>
  level[confidence] ? <Tip tip={<Told {...told} />}>{level[confidence]}</Tip> : <>Not told</>

/** The same as a badge. */
export const ConfidenceBadge = ({ confidence, ...told }: ConfidenceProps) =>
  level[confidence] ? (
    <Tip placement="below" align="start" tip={<Told {...told} />}>
      <Badge tone="neutral">{`${level[confidence]} confidence`}</Badge>
    </Tip>
  ) : null
