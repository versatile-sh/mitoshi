import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { useGitHubActions, type GitHubActions } from './useGitHubActions'

const held = vi.hoisted(() => ({ mode: 'server' }))
vi.mock('../../app/config', () => ({ useConfig: () => ({ mode: held.mode, repos: [] }) }))

type Sent = { url: string; method: string; body: unknown }

const sent: Sent[] = []
const answer = { status: 200, body: { ok: true } as unknown }

const hookOf = (repo: string): GitHubActions => {
  let hook: GitHubActions | undefined
  const Probe = () => {
    hook = useGitHubActions(repo)
    return null
  }
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <Probe />
    </Provider>,
  )
  if (!hook) throw new Error('the hook did not run')
  return hook
}

beforeEach(() => {
  sent.length = 0
  answer.status = 200
  answer.body = { ok: true }
  held.mode = 'server'
  setTransport({ mode: 'server', url: ({ path }) => `http://127.0.0.1/${path}`, stream: () => null })
  vi.stubGlobal('location', { hash: '', search: '', pathname: '/' })
  vi.stubGlobal('fetch', async (request: Request) => {
    sent.push({ url: request.url, method: request.method, body: await request.json() })
    return Response.json(answer.body, { status: answer.status })
  })
})

afterEach(() => {
  vi.unstubAllGlobals()
  setTransport(createTransport('demo'))
})

describe('useGitHubActions', () => {
  it('sends nothing by itself', () => {
    hookOf('o/r')
    expect(sent).toEqual([])
  })

  it('posts the action with its body, once', async () => {
    const took = await hookOf('o/r').run('github/runs/cancel', { repo: 'o/r', run_id: 42 }, 'Asked.')
    expect(took).toBe(true)
    expect(sent).toEqual([
      { url: 'http://127.0.0.1/github/runs/cancel', method: 'POST', body: { repo: 'o/r', run_id: 42 } },
    ])
  })

  it('says that it was not taken when the server refuses it', async () => {
    answer.status = 403
    answer.body = { title: 'Forbidden', detail: 'Your role cannot cancel a run.' }
    expect(await hookOf('o/r').run('github/runs/cancel', { repo: 'o/r', run_id: 42 }, 'Asked.')).toBe(false)
  })

  it('sends nothing in the demo and says that it worked', async () => {
    held.mode = 'demo'
    expect(await hookOf('o/r').run('github/runs/cancel', { repo: 'o/r', run_id: 42 }, 'Asked.')).toBe(true)
    expect(sent).toEqual([])
  })
})
