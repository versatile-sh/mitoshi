import type { ReactNode } from 'react'
import { editPlace } from '../../app/address'
import { href } from '../../app/route'
import { Button, CodeBlock, LinkButton } from '../../ui'
import { missingFix, type GithubStatus } from './read'
import { LOGIN_COMMAND, TOKEN_COMMAND } from './snippets'
import './empty.css'

const GH_HOME = 'https://cli.github.com'

const Away = ({ to, children }: { to: string; children: ReactNode }) => (
  <a className="goes" href={to} target="_blank" rel="noreferrer noopener">
    {children}
  </a>
)

/** The words that lead to the page of GitHub on which a token is made, plain when the server does not name it. */
export const TokenPage = ({ page, children }: { page: string; children: string }) =>
  page ? <Away to={page}>{children}</Away> : children

/** The way to a page with sample data, in a tab of its own, so that the page that waits for GitHub stays. */
export const SeeExample = ({ at = href({ name: 'overview' }) }: { at?: string }) => (
  <LinkButton href={editPlace(at, (q) => q.set('demo', ''))} apart>
    See an example
  </LinkButton>
)

type WaysInProps = { status: GithubStatus; recheck: () => void }

/** How Mitoshi gets to read GitHub: what to type, where gh and a token come from, and sample data to look at before that. */
export const WaysIn = ({ status, recheck }: WaysInProps) => {
  const { command } = missingFix(status)
  return (
    <div className="ways">
      {command ? <CodeBlock {...command} /> : null}
      {command?.code === LOGIN_COMMAND ? (
        <>
          <p>
            No <code>gh</code> on this machine? <Away to={GH_HOME}>Get it from GitHub</Away>, or{' '}
            <TokenPage page={status.tokenPage}>make a token</TokenPage>: choose All repositories on that page,
            then start Mitoshi again with the token.
          </p>
          <CodeBlock code={TOKEN_COMMAND} label="token export command" />
        </>
      ) : command ? (
        <p>
          <TokenPage page={status.tokenPage}>Make a new token</TokenPage> and choose All repositories on that
          page.
        </p>
      ) : null}
      <div className="ways-do">
        <Button icon="refresh" onClick={recheck}>
          Check again
        </Button>
        <SeeExample />
      </div>
    </div>
  )
}
