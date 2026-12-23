import { Fragment } from 'react'
import type { RepoCardData } from '../overview/types'
import { someNames } from './fleetRepos'

/** The first of some repositories by name and how many more there are; a line never ends inside a name. */
export const SomeNames = ({ cards }: { cards: readonly RepoCardData[] }) => {
  const { names, rest } = someNames(cards)
  return (
    <>
      {names.map((name, i) => (
        <Fragment key={name}>
          {i === 0 ? '' : rest > 0 ? ', ' : ' and '}
          <span className="rl-whole">{name}</span>
        </Fragment>
      ))}
      {rest > 0 ? ` and ${rest} more` : ''}
    </>
  )
}
