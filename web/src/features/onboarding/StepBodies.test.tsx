import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { readSettings } from '../settings/model'
import type { GithubStatus } from './read'
import { StepBody } from './StepBodies'
import { deriveSteps, type SetupFacts } from './steps'

vi.mock('../settings/api', async (original) => ({
  ...(await original<typeof import('../settings/api')>()),
  useSettingsQuery: () => ({
    data: readSettings({ writable: true, general: { can_follow: true, repos: [] }, detectors: [] }),
    isLoading: false,
  }),
}))

const status = (over: Partial<GithubStatus> = {}): GithubStatus => ({
  source: 'gh',
  connected: true,
  scopes: ['gist'],
  rate: { limit: 5000, remaining: 4454, reset: '2100-01-01T00:00:00Z' },
  noLimit: false,
  problem: '',
  tokenPage: 'https://github.com/settings/tokens',
  ...over,
})

const facts = (over: Partial<SetupFacts> = {}): SetupFacts => ({
  mode: 'local',
  github: { kind: 'ready', status: status() },
  signedIn: false,
  followed: ['acme/web'],
  sampled: { kind: 'unsampled', repo: 'acme/web' },
  localRepos: ['local/web'],
  confirmed: [],
  ...over,
})

const wordsOf = (f: SetupFacts): string => {
  const html = renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: f.mode, repos: f.followed }}>
        {deriveSteps(f).map((s) => (
          <section key={s.id}>
            <h2>{s.title}</h2>
            <p>{s.detail}</p>
            <StepBody id={s.id} facts={f} recheck={() => undefined} />
          </section>
        ))}
      </ConfigProvider>
    </Provider>,
  )
  return html.replace(/<pre[\s\S]*?<\/pre>/g, ' ').replace(/<[^>]*>/g, ' ')
}

const TRADE =
  /\bscopes?\b|rate limit|\brunners?\b|\bsamples\b|\bsha\b|\bi\/o\b|out-of-memory|\bexits?\b|\bapi\b|127\.0\.0\.1|\bpins?\b|\bfix prompt\b|identity provider/gi

describe('the steps of the setup guide', () => {
  const states: Record<string, SetupFacts> = {
    'with a token': facts(),
    'without one': facts({
      github: { kind: 'ready', status: status({ source: 'none', connected: false }) },
      followed: [],
      sampled: { kind: 'no-runs' },
      localRepos: [],
    }),
    'with one that GitHub does not know': facts({
      github: {
        kind: 'ready',
        status: status({ source: 'GH_TOKEN', connected: false, problem: 'bad_credentials' }),
      },
    }),
    'with a limit that is used up': facts({
      github: { kind: 'ready', status: status({ connected: false, problem: 'rate_limited' }) },
    }),
    'with sample data': facts({ mode: 'demo', github: { kind: 'skipped' } }),
    'on a team server': facts({ mode: 'server', github: { kind: 'skipped' } }),
  }
  for (const [name, f] of Object.entries(states))
    it(`need no word of the trade ${name}`, () => {
      expect(wordsOf(f).match(TRADE)).toBeNull()
    })

  it('say nothing of repositories that this start does not show', () => {
    expect(wordsOf(facts())).not.toMatch(/every repository/i)
  })
})
