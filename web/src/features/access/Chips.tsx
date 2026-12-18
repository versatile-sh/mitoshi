import { Badge } from '../../ui'

/** A wrapping row of monospace badges. */
export const Chips = ({ values }: { values: string[] }) => (
  <span className="ac-chips">
    {values.map((v) => (
      <Badge key={v} tone="neutral">
        <span className="mono">{v}</span>
      </Badge>
    ))}
  </span>
)
