import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import type { AppConfig } from '../../model/types'
import { readSettings } from '../settings/model'
import { NoFollowedRepos } from './empty'
import type { GithubStatus } from './read'

let github: GithubStatus | null = null

vi.mock('./api', async (original) => ({
  ...(await original<typeof import('./api')>()),
  useGithubStatusQuery: () => ({ data: github, isLoading: false }),
}))

vi.mock('../settings/api', async (original) => ({
  ...(await original<typeof import('../settings/api')>()),
  useSettingsQuery: () => ({
    data: readSettings({ writable: true, general: { can_follow: true, repos: [] }, detectors: [] }),
    isLoading: false,
  }),
}))

const server = (over: Partial<AppConfig> = {}): AppConfig => ({ mode: 'server', repos: [], ...over })

const html = (config: AppConfig): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <NoFollowedRepos />
      </ConfigProvider>
    </Provider>,
  )

const local = (status: Partial<GithubStatus>) => {
  github = {
    source: 'gh',
    connected: true,
    scopes: null,
    rate: null,
    noLimit: false,
    problem: '',
    tokenPage: 'https://ghes.example.org/settings/tokens',
    ...status,
  }
  return html({ mode: 'local', repos: [], empty_reason: 'signed_out' })
}

describe('NoFollowedRepos', () => {
  describe('on a team server that says the person is signed out', () => {
    const out = html(server({ empty_reason: 'signed_out' }))

    it('asks the person to sign in and says what they will see', () => {
      expect(out).toContain('Sign in to see your repositories')
      expect(out).toContain('the repositories your GitHub account can read, and nothing else')
    })

    it('has one primary action that opens the sign-in page', () => {
      expect(out).toMatch(/<a href="\/login" class="route-link btn btn-primary"/)
    })
  })

  describe('on a team server whose GitHub account reads no repository of the organization', () => {
    const out = html(server({ empty_reason: 'no_github_access', org: 'acme', user: 'octocat' }))

    it('says the account cannot read any repository of the organization and to ask an org admin', () => {
      expect(out).toContain('Your GitHub account can&#x27;t read any repository of acme.')
      expect(out).toContain('Ask an org admin for access.')
    })

    it('names the signed-in login', () => {
      expect(out).toMatch(/Signed in as <span class="mono">octocat<\/span>/)
    })

    it('offers to switch account and does not open a repository', () => {
      expect(out).toContain('Switch account')
      expect(out).not.toContain('href="/r/')
    })

    it('names every organization the server lists', () => {
      expect(html(server({ empty_reason: 'no_github_access', org: 'acme,beta', user: 'octocat' }))).toContain(
        'any repository of acme, beta.',
      )
    })

    it('falls back to the organization of the repository list when the server names none', () => {
      expect(
        html(server({ empty_reason: 'no_github_access', repos: ['beta/app'], user: 'octocat' })),
      ).toContain('any repository of beta.')
    })

    it('says this organization when nothing names one', () => {
      expect(html(server({ empty_reason: 'no_github_access', user: 'octocat' }))).toContain(
        'any repository of this organization.',
      )
    })

    it('leaves the login out when the session is a company identity that is not linked yet', () => {
      expect(html(server({ empty_reason: 'no_github_access', user: 'sso' }))).not.toContain('Signed in as')
    })

    it('leaves the login out when nobody is signed in', () => {
      expect(html(server({ empty_reason: 'no_github_access', user: null }))).not.toContain('Signed in as')
    })
  })

  describe('on a team server that follows nothing', () => {
    const out = html(server({ empty_reason: 'nothing_followed' }))

    it('points the administrator at the org key of the configuration', () => {
      expect(out).toContain('No repository followed yet')
      expect(out).toMatch(/<code class="mono">org:<\/code>/)
    })

    it('links the configuration reference', () => {
      expect(out).toContain('https://github.com/versatile-sh/mitoshi/blob/main/docs/CONFIG.md')
    })
  })

  describe('on a team server where the GitHub account is not linked', () => {
    const out = html(server({ empty_reason: 'not_linked', user: 'sso' }))

    it('asks to link the account with one primary action', () => {
      expect(out).toContain('Link your GitHub account')
      expect(out).toMatch(/<a class="btn btn-primary"[^>]*href="\/auth\/link"/)
    })
  })

  describe('on a team server that opened no repository to a person without a GitHub account', () => {
    const out = html(server({ empty_reason: 'nothing_opened', user: 'tess@acme.test', without_github: true }))

    it('says who can open one and offers the link', () => {
      expect(out).toContain('No repository is open to you')
      expect(out).toMatch(/<a class="btn[^>]*href="\/auth\/link"/)
    })
  })

  describe('with a reason this build does not know', () => {
    it('shows the generic team server text', () => {
      const out = html(server({ empty_reason: 'a_newer_reason' }))
      expect(out).toContain('This team server follows the repositories of its configuration')
    })
  })

  describe('without a reason', () => {
    it('shows the generic team server text', () => {
      expect(html(server())).toContain('This team server follows the repositories of its configuration')
    })
  })

  describe('on a local server', () => {
    it('offers to follow a repository by its name, whatever the server says', () => {
      const out = local({})
      expect(out).toContain('Name one that your token can read')
      expect(out).toContain('placeholder="owner/repo"')
      expect(out).not.toContain('Sign in to see your repositories')
    })

    it('says that nobody is signed in, with the command that does it', () => {
      const out = local({ source: 'none', connected: false })
      expect(out).toContain('GitHub is not connected')
      expect(out).toContain('you are not signed in there yet')
      expect(out).toContain('gh auth login')
      expect(out).not.toContain('placeholder="owner/repo"')
    })

    it('says where gh and a token come from, on the GitHub it reads', () => {
      const out = local({ source: 'none', connected: false })
      expect(out).toMatch(/href="https:\/\/cli\.github\.com"[^>]*>Get it from GitHub</)
      expect(out).toMatch(/href="https:\/\/ghes\.example\.org\/settings\/tokens"[^>]*>make a token</)
      expect(out).toContain('export MITOSHI_TOKEN=')
    })

    it('offers sample data to somebody who has nothing to see yet', () => {
      for (const status of [
        {},
        { source: 'none', connected: false },
        { connected: false, problem: 'unreachable' },
      ])
        expect(local(status)).toMatch(
          /<a class="btn[^>]*href="\/\?demo=?" target="_blank"[^>]*><span[^>]*>See an example</,
        )
    })

    it('says that the network failed, and does not ask to sign in', () => {
      const out = local({ connected: false, problem: 'unreachable' })
      expect(out).toContain('could not reach GitHub')
      expect(out).toContain('tries again by itself')
      expect(out).not.toContain('gh auth login')
    })

    it('asks for a new value when the refused token came from a variable, which gh cannot replace', () => {
      const out = local({ source: 'MITOSHI_TOKEN', connected: false, problem: 'bad_credentials' })
      expect(out).toContain('Set MITOSHI_TOKEN to a new token, then start Mitoshi again')
      expect(out).toContain('export MITOSHI_TOKEN=')
      expect(out).toMatch(/href="https:\/\/ghes\.example\.org\/settings\/tokens"[^>]*>Make a new token</)
      expect(out).not.toContain('gh auth login')
    })
  })
})
