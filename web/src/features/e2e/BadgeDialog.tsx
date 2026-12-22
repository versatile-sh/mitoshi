import { useState } from 'react'
import { createPortal } from 'react-dom'
import { isLoopback } from '../../lib/loopback'
import { sameRepo } from '../../lib/workspace'
import { Button, CodeBlock, Dialog, ErrorState, Note, SelectField, Skeleton } from '../../ui'
import { isLocalRepo } from '../fleet/derive'
import { badgePicture, useOpenBadgesQuery } from './badgeApi'
import { badgeMarkdown, badgeYaml, type BadgePick, type OpenBadge } from './badgeText'

const choices = (first: string, names: string[]) => [
  { value: '', label: first },
  ...names.map((n) => ({ value: n, label: n })),
]

/** How to put the badge of a repository in a README, for one the server gives to anybody. */
export const BadgeSnippet = ({ badge }: { badge: OpenBadge }) => {
  const [pick, setPick] = useState<BadgePick>({ branch: '', workflow: '' })
  const { repo, branches, workflows } = badge
  return (
    <div className="e2e-badge">
      <p>
        Shows how the browser tests of the newest completed run ended. Anybody who has the address sees it,
        without a login.
      </p>
      {branches.length + workflows.length > 0 ? (
        <div className="e2e-badge-pick">
          {branches.length > 0 ? (
            <SelectField
              label="Branch"
              value={pick.branch}
              options={choices('Default branch', branches)}
              onChange={(branch) => setPick({ ...pick, branch })}
            />
          ) : null}
          {workflows.length > 0 ? (
            <SelectField
              label="Workflow"
              value={pick.workflow}
              options={choices('Any workflow', workflows)}
              onChange={(workflow) => setPick({ ...pick, workflow })}
            />
          ) : null}
        </div>
      ) : null}
      <img className="e2e-badge-now" src={badgePicture(repo, pick)} alt="The badge now" />
      <CodeBlock code={badgeMarkdown(repo, pick, location)} label="Markdown of the badge" />
      {isLoopback(location.hostname) ? (
        <Note icon="alert" tone="warn">
          Only this machine reaches {location.hostname}, so GitHub cannot show the picture. Copy the Markdown
          from the address others use.
        </Note>
      ) : (
        <Note>GitHub loads the picture from its own servers, so they must reach {location.hostname}.</Note>
      )}
    </div>
  )
}

/** How to open the badge of a repository that has none yet. */
export const BadgeClosed = ({ repo }: { repo: string }) => (
  <div className="e2e-badge">
    <p>
      {repo} has no badge yet. Whoever runs this server can open it: add these lines to the configuration file
      and start the server again. From then on anybody who has the address sees how its browser tests ended,
      without a login.
    </p>
    <CodeBlock code={badgeYaml(repo)} label="configuration of the badge" />
  </div>
)

const BadgeBody = ({ repo }: { repo: string }) => {
  const { data, isLoading, error, refetch } = useOpenBadgesQuery(undefined, {
    refetchOnMountOrArgChange: true,
  })
  if (isLoading) return <Skeleton lines={5} />
  if (!data) return <ErrorState error={error} onRetry={() => void refetch()} />
  const badge = data.find((b) => sameRepo(b.repo, repo))
  return badge ? <BadgeSnippet badge={badge} /> : <BadgeClosed repo={repo} />
}

/** The action that gives the Markdown of the badge of a repository; one of this machine has no address for a README. */
export const BadgeAction = ({ repo }: { repo: string }) => {
  const [open, setOpen] = useState<boolean>()
  if (isLocalRepo(repo)) return null
  return (
    <>
      <Button icon="image" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        Badge
      </Button>
      {open === undefined
        ? null
        : createPortal(
            <Dialog open={open} onClose={() => setOpen(false)} title="Badge for a README">
              <BadgeBody repo={repo} />
            </Dialog>,
            document.body,
          )}
    </>
  )
}
