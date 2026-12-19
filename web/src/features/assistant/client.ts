import { currentTransport } from '../../api/api'
import { fromStatus, toProblem, type Problem } from '../../lib/problem'
import { redirectToLogin } from '../login/redirect'
import { createSseParser, readEvent, type ChatEvent, type ChatRequest } from './protocol'

export type StreamEnd =
  | { kind: 'closed' }
  | { kind: 'aborted' }
  | { kind: 'network' }
  | { kind: 'http'; problem: Problem }

export type ChatDeps = { fetch: typeof fetch; url: string; mode: 'local' | 'server' | 'demo' }

const defaultDeps = (): ChatDeps => {
  const transport = currentTransport()
  return {
    fetch: (input, init) => fetch(input, init),
    url: transport.url({ path: 'assistant/chat' }),
    mode: transport.mode,
  }
}

const isAbort = (e: unknown): boolean => e instanceof DOMException && e.name === 'AbortError'

const problemOf = async (res: Response): Promise<Problem> => {
  const data: unknown = await res.json().catch(() => null)
  const problem = toProblem({ status: res.status, data })
  const retry = Number(res.headers.get('retry-after'))
  return problem.retryAfterS === null && Number.isFinite(retry) && retry > 0
    ? { ...problem, retryAfterS: retry }
    : problem
}

const isEventStream = (res: Response): boolean =>
  res.body !== null && (res.headers.get('content-type') ?? '').toLowerCase().includes('text/event-stream')

/** Posts one question and reads the answer as it streams, calling `onEvent` for each event; aborting `signal` cancels the turn on the server. */
export const streamChat = async (
  request: ChatRequest,
  signal: AbortSignal,
  onEvent: (event: ChatEvent) => void,
  deps: ChatDeps = defaultDeps(),
): Promise<StreamEnd> => {
  let res: Response
  try {
    res = await deps.fetch(deps.url, {
      method: 'POST',
      headers: { 'content-type': 'application/json', accept: 'text/event-stream' },
      body: JSON.stringify(request),
      credentials: 'same-origin',
      signal,
    })
  } catch (e) {
    return signal.aborted || isAbort(e) ? { kind: 'aborted' } : { kind: 'network' }
  }
  if (!res.ok) {
    redirectToLogin(res.status, deps.mode)
    return { kind: 'http', problem: await problemOf(res) }
  }
  if (!isEventStream(res) || res.body === null)
    return { kind: 'http', problem: fromStatus(502, 'The server did not answer with an event stream.') }
  const parser = createSseParser()
  const sink = new WritableStream<string>({
    write(text) {
      for (const frame of parser.push(text)) {
        const event = readEvent(frame)
        if (event !== null) onEvent(event)
      }
    },
  })
  try {
    await res.body.pipeThrough(new TextDecoderStream()).pipeTo(sink, { signal })
    return { kind: 'closed' }
  } catch (e) {
    return signal.aborted || isAbort(e) ? { kind: 'aborted' } : { kind: 'network' }
  }
}
