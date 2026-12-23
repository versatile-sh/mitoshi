import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../app/store'
import { jobLogApi } from '../features/joblog/api'
import { PAUSES_MS } from '../lib/again'
import { LocalRequest } from '../testing/localRequest'
import { api, setTransport } from './api'
import { createTransport, detectMode } from './transport'

const probe = api.injectEndpoints({
  endpoints: (b) => ({
    probeOfRead: b.query<unknown, string>({ query: (path) => ({ path }) }),
    probeOfWrite: b.mutation<unknown, string>({ query: (path) => ({ path, method: 'POST', body: {} }) }),
  }),
})

const LOG = { repo: 'acme/web', id: 1, attempt: 1, job: 2, done: true }

const dropped = () => Promise.reject(new TypeError('Failed to fetch'))

const cutOff = () =>
  Promise.resolve(
    new Response(new ReadableStream({ start: (stream) => stream.error(new TypeError('network error')) }), {
      headers: { 'content-type': 'text/plain' },
    }),
  )

const json = (body: unknown) => () =>
  Promise.resolve(new Response(JSON.stringify(body), { headers: { 'content-type': 'application/json' } }))

const text = (body: string) => () =>
  Promise.resolve(new Response(body, { headers: { 'content-type': 'text/plain' } }))

const answerWith = (...answers: (() => Promise<Response>)[]) => {
  const ask = vi.fn<(_: unknown) => Promise<Response>>(() => (answers.shift() ?? dropped)())
  vi.stubGlobal('fetch', ask)
  return ask
}

const pass = () => vi.advanceTimersByTimeAsync(PAUSES_MS.reduce((sum, ms) => sum + ms, 100))

beforeEach(() => {
  vi.useFakeTimers()
  setTransport(createTransport('local'))
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('location', { search: '', pathname: '/', hash: '' })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('a request that a dropped connection ended', () => {
  it('is asked again until an answer comes', async () => {
    const ask = answerWith(dropped, dropped, json({ runs: 3 }))
    const answer = createStore().dispatch(probe.endpoints.probeOfRead.initiate('runs'))
    await pass()
    expect((await answer).data).toEqual({ runs: 3 })
    expect(ask).toHaveBeenCalledTimes(3)
  })

  it('fails after the last pause', async () => {
    const ask = answerWith()
    const answer = createStore().dispatch(probe.endpoints.probeOfRead.initiate('runs'))
    await pass()
    expect((await answer).error).toMatchObject({ status: 'FETCH_ERROR' })
    expect(ask).toHaveBeenCalledTimes(PAUSES_MS.length + 1)
  })

  it('is asked once when it changes something', async () => {
    const ask = answerWith()
    const answer = createStore().dispatch(probe.endpoints.probeOfWrite.initiate('follows'))
    await pass()
    expect(await answer).toMatchObject({ error: { status: 'FETCH_ERROR' } })
    expect(ask).toHaveBeenCalledTimes(1)
  })

  it('is asked once when the reader left before', async () => {
    const ask = answerWith()
    const answer = createStore().dispatch(probe.endpoints.probeOfRead.initiate('runs'))
    answer.abort()
    await pass()
    expect(ask).toHaveBeenCalledTimes(1)
  })
})

describe('the log of a job', () => {
  it('is asked again when the connection dropped, also in the middle of it', async () => {
    const ask = answerWith(dropped, cutOff, text('one\ntwo'))
    const answer = createStore().dispatch(jobLogApi.endpoints.jobLog.initiate(LOG))
    await pass()
    expect((await answer).data).toEqual({ text: 'one\ntwo', skipped: 0 })
    expect(ask).toHaveBeenCalledTimes(3)
  })
})

describe('the first question of the page', () => {
  it('is asked again when the connection dropped', async () => {
    const ask = answerWith(dropped, json({ mode: 'local', repos: ['acme/web'] }))
    const answer = detectMode()
    await pass()
    expect((await answer).mode).toBe('local')
    expect(ask).toHaveBeenCalledTimes(2)
  })

  it('is asked once when the server takes too long', async () => {
    const ask = answerWith(() => Promise.reject(new DOMException('timed out', 'TimeoutError')))
    const answer = expect(detectMode()).rejects.toThrow('The server did not answer.')
    await pass()
    await answer
    expect(ask).toHaveBeenCalledTimes(1)
  })
})
