import { useConfig } from '../../app/config'
import { Banner, CopyButton, ErrorState, Icon, RouteLink, Skeleton } from '../../ui'
import { BrandMark } from '../integrations/Brand'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { useProvidersQuery } from './api'
import { DoorCard } from './DoorCard'
import { linkAddress, loginProblem, type AuthProvider, type LoginSaid } from './read'

const ProviderMark = ({ kind }: { kind: string }) =>
  kind === 'github' ? (
    <span aria-hidden="true">
      <BrandMark brand="github" />
    </span>
  ) : (
    <Icon name="key" size={16} />
  )

const OpenMitoshi = () => (
  <RouteLink className="btn btn-primary lg-provider" to="/">
    <span className="btn-label">Open Mitoshi</span>
  </RouteLink>
)

type WayProps = { provider: AuthProvider; look: string; sample: boolean }

const Way = ({ provider: { kind, name, url }, look, sample }: WayProps) => {
  const label = (
    <>
      <ProviderMark kind={kind} />
      <span className="btn-label">Continue with {name}</span>
    </>
  )
  return sample ? (
    <RouteLink className={look} to="/">
      {label}
    </RouteLink>
  ) : (
    <a className={look} href={url}>
      {label}
    </a>
  )
}

/** One button for each way to sign in; a way that is alone is the main action, and a `sample` one leads to Home. */
export const Providers = ({ providers, sample }: { providers: AuthProvider[]; sample: boolean }) => {
  const look = `btn lg-provider ${providers.length === 1 ? 'btn-primary' : 'btn-secondary is-listed'}`
  return (
    <ul className="lg-providers">
      {providers.map((p) => (
        <li key={p.id}>
          <Way provider={p} look={look} sample={sample} />
        </li>
      ))}
    </ul>
  )
}

const Link = ({ said }: { said: LoginSaid }) => (
  <>
    <p className="lg-text">
      You are signed in with your company identity. Link your GitHub account so that Mitoshi shows only the
      repositories you can read.
    </p>
    <a className="btn btn-primary lg-provider" href={linkAddress(said)}>
      <Icon name="link" />
      <span className="btn-label">{said.error ? 'Choose a GitHub account' : 'Link GitHub account'}</span>
    </a>
  </>
)

const Ways = ({ sample }: { sample: boolean }) => {
  const { data, isLoading, isError, error, refetch } = useProvidersQuery()
  if (isLoading) return <Skeleton lines={3} />
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (!data || data.length === 0)
    return (
      <GuidedEmpty
        title="Nobody can sign in yet"
        why="The person who runs this server has to add a way to sign in, such as GitHub or the sign-in of the company."
        action={docsAction('AUTH.md', 'Read how to add one')}
      />
    )
  return <Providers providers={data} sample={sample} />
}

const Problem = ({ said }: { said: LoginSaid }) => {
  const { data } = useProvidersQuery()
  const problem = loginProblem(said, data ?? [])
  if (!problem) return null
  return (
    <>
      <Banner tone="danger">{problem.text}</Banner>
      {problem.request ? (
        <div className="lg-attempt lg-note muted">
          <p>
            For your administrator: this attempt is <code className="mono">{problem.request}</code> in the
            log.
          </p>
          <CopyButton text={problem.request} label={null} subject="the id of this attempt" />
        </div>
      ) : null}
    </>
  )
}

const Reach = () => (
  <p className="lg-note muted">
    You see the repositories your GitHub account can read, and those that an administrator opened to you. From
    a terminal, run <code className="mono">mitoshi login --server {location.origin}</code>.
  </p>
)

/** Full-page sign-in of a team server: one button per way to sign in, and why an attempt did not work. A local server says that nobody signs in there. */
export const LoginPage = ({ said }: { said: LoginSaid }) => {
  const { mode, user } = useConfig()
  if (mode === 'local')
    return (
      <DoorCard title="Nobody signs in here">
        <p className="lg-text">
          This Mitoshi runs on your own machine. It asks for no account and no password. Only a team server
          has a sign-in page, once its administrator adds a way to sign in.
        </p>
        <OpenMitoshi />
      </DoorCard>
    )
  if (user && user !== 'sso')
    return (
      <DoorCard title={`Signed in as ${user}`}>
        <Problem said={said} />
        <OpenMitoshi />
        <Reach />
      </DoorCard>
    )
  return (
    <DoorCard title="Sign in">
      <Problem said={said} />
      {user === 'sso' ? <Link said={said} /> : <Ways sample={mode === 'demo'} />}
      <Reach />
    </DoorCard>
  )
}
