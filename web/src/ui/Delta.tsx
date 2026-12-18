import { signedPct } from '../lib/format'
import { Icon } from './Icon'

export type DeltaProps = {
  pct: number | null
  floor?: number
  verdict?: 'worse' | 'better'
  steady?: boolean
}

/** A duration's move as an arrow and a signed percentage: up is worse; `verdict` overrides the sign, `steady` says so below `floor`. */
export const Delta = ({ pct, floor = 2, verdict, steady = false }: DeltaProps) => {
  if (pct === null) return steady ? <span className="muted">–</span> : null
  if (verdict === undefined && Math.abs(pct) < floor)
    return steady ? <span className="muted mono">steady</span> : null
  const worse = verdict === undefined ? pct > 0 : verdict === 'worse'
  return (
    <span className={worse ? 'delta is-worse' : 'delta is-better'}>
      <Icon name={worse ? 'arrow-up' : 'arrow-down'} size={12} />
      {signedPct(pct)}
    </span>
  )
}
