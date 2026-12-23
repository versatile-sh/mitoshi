import { useConfig } from '../../app/config'
import { Logo, Wordmark } from '../../shell/Logo'
import { Banner, ErrorState, Icon, Skeleton, RouteLink, type IconName } from '../../ui'
import { useProvidersQuery } from './api'
import { linkAddress, loginProblem, type AuthProvider, type LoginSaid } from './read'
import './login.css'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const iconOf = (kind: string): IconName => (kind === 'github' ? 'code' : 'key')

const Providers = ({ providers }: { providers: AuthProvider[] }) => (
  <ul className="lg-providers">
    {providers.map((p) => (
      <li key={p.id}>
        <a className="btn btn-secondary lg-provider" href={p.url}>
          <Icon name={iconOf(p.kind)} />
          <span className="btn-label">Continue with {p.name}</span>
        </a>
      </li>
    ))}
  </ul>
)

const Link = ({ said }: { said: LoginSaid }) => (
  <div className="lg-link">
    <p>
      You are signed in with your company identity. Link your GitHub account so mitoshi can show only the
      repositories you can read.
    </p>
    <a className="btn btn-primary lg-provider" href={linkAddress(said)}>
      <Icon name="link" />
      <span className="btn-label">{said.error ? 'Choose a GitHub account' : 'Link GitHub account'}</span>
    </a>
  </div>
)

const Body = ({ linkPending, said }: { linkPending: boolean; said: LoginSaid }) => {
  const { data, isLoading, isError, error, refetch } = useProvidersQuery()
  if (linkPending) return <Link said={said} />
  if (isLoading) return <Skeleton lines={3} />
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (!data || data.length === 0)
    return (
      <GuidedEmpty
        title="No sign-in method"
        why="This server has no identity provider configured."
        action={docsAction('AUTH.md', 'Read how to add a provider')}
      />
    )
  return <Providers providers={data} />
}

const Problem = ({ said }: { said: LoginSaid }) => {
  const { data } = useProvidersQuery()
  const problem = loginProblem(said, data ?? [])
  if (!problem) return null
  return (
    <>
      <Banner tone="danger">{problem.text}</Banner>
      {problem.request ? (
        <p className="lg-note muted">
          For your administrator, this attempt is <code className="mono">{problem.request}</code> in the log.
        </p>
      ) : null}
    </>
  )
}

/** Full-page sign-in: the product mark, one button per configured identity provider and why an attempt did not work. */
export const LoginPage = ({ said }: { said: LoginSaid }) => {
  const config = useConfig()
  const signedIn = Boolean(config.user) && config.user !== 'sso'
  return (
    <main className="lg-page">
      <section className="lg-card" aria-labelledby="lg-title">
        <header className="login-head">
          <Logo size={40} />
          <Wordmark />
        </header>
        <h1 id="lg-title" className="lg-title">
          {signedIn ? `Signed in as ${config.user}` : 'Sign in'}
        </h1>
        <Problem said={said} />
        {signedIn ? (
          <RouteLink className="btn btn-primary lg-provider" to="/">
            <Icon name="arrow-right" />
            <span className="btn-label">Open the dashboard</span>
          </RouteLink>
        ) : (
          <Body linkPending={config.user === 'sso'} said={said} />
        )}
        <p className="lg-note muted">
          You see the repositories your GitHub account can read, and those that an administrator opened to
          you. From a terminal, run <code className="mono">mitoshi login --server {location.origin}</code>.
        </p>
      </section>
    </main>
  )
}
