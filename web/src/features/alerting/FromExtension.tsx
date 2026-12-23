import { href } from '../../app/route'
import { RouteLink } from '../../ui'

/** Names the extension that brings a rule or a sink, with the way to it. */
export const FromExtension = ({ name }: { name: string }) => (
  <>
    From the extension{' '}
    <RouteLink className="goes mono" to={href({ name: 'settings', tab: 'extensions' })}>
      {name}
    </RouteLink>
  </>
)
