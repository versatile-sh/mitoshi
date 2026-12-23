import { SIGN_ON_GUIDE } from '../fleet/firstRead'
import { GuideLink } from '../help/GuideLink'
import { useFleetReposQuery } from '../workspace/api'

const keptBack = (orgs: number): string =>
  orgs === 1
    ? 'The repositories of 1 organization are missing: its single sign-on (SSO) has not let the token in yet.'
    : `The repositories of ${orgs} organizations are missing: their single sign-on (SSO) has not let the token in yet.`

/** What the limit of the server leaves out, and why these. */
export const overLimit = (repos: number): string =>
  repos === 1
    ? '1 more repository that your token can read is left out, because its last push is older.'
    : `${repos} more repositories that your token can read are left out, because their last push is older.`

/** Leads to the ways to choose which repositories are followed. */
export const ChooseRepos = () => (
  <GuideLink slug="33-which-repositories-appear" at="choose-the-repositories">
    Choose which ones
  </GuideLink>
)

/** What the list of repositories lacks although the person can see it on GitHub, and how to get it. */
export const MissingRepos = () => {
  const { leftOut, notFollowed } = useFleetReposQuery(undefined, {
    selectFromResult: ({ data }) => ({ leftOut: data?.leftOut ?? 0, notFollowed: data?.notFollowed ?? 0 }),
  })
  return (
    <>
      {leftOut > 0 ? (
        <p className="rl-missing muted">
          {keptBack(leftOut)}{' '}
          <GuideLink slug={SIGN_ON_GUIDE.guide} at={SIGN_ON_GUIDE.anchor}>
            How to allow the token
          </GuideLink>
        </p>
      ) : null}
      {notFollowed > 0 ? (
        <p className="rl-missing muted">
          {overLimit(notFollowed)} <ChooseRepos />
        </p>
      ) : null}
    </>
  )
}
