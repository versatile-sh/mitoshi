import { signedPct } from '../../lib/format'
import { Icon } from '../../ui'
import { directionOf } from './derive'
import './trends.css'

/** The move of a duration against its own earlier half, as an arrow and a percentage; steady moves say so. */
export const Move = ({ value }: { value: number | null }) => {
  if (value === null) return <span className="muted">–</span>
  const dir = directionOf(value)
  if (dir === 'flat') return <span className="muted mono">steady</span>
  return (
    <span className={dir === 'up' ? 'tr-move is-worse mono' : 'tr-move is-better mono'}>
      <Icon name={dir === 'up' ? 'arrow-up' : 'arrow-down'} size={12} />
      {signedPct(value)}
    </span>
  )
}
