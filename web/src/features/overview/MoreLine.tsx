import { RouteLink } from '../../ui'

/** The last line of a list that shows only what fits: how many are left, and the way to them. */
export const MoreLine = ({ hidden, to }: { hidden: number; to: string }) =>
  hidden > 0 ? (
    <p className="hm-more">
      <RouteLink className="goes" to={to}>{`and ${hidden} more`}</RouteLink>
    </p>
  ) : null
