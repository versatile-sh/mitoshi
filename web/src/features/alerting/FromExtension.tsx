import { href } from '../../app/route'
import { RouteLink } from '../../ui'
import { extensionAt } from '../extensions/words'

/** Names the extension that brings a rule or a sink, with the way to it. */
export const FromExtension = ({ name }: { name: string }) => (
  <>
    From the extension{' '}
    <RouteLink
      className="goes mono"
      to={href({ name: 'settings', tab: 'extensions', query: `at=${extensionAt(name)}` })}
    >
      {name}
    </RouteLink>
  </>
)
