import { Tip } from '../../ui'
import { reachText } from './words'

/** Which repositories something reaches; more than one shows their names under the pointer. */
export const Reach = ({ repos }: { repos: readonly string[] }) =>
  repos.length > 1 ? (
    <Tip tip={repos.join(', ')}>
      <span>{reachText(repos)}</span>
    </Tip>
  ) : (
    reachText(repos)
  )
