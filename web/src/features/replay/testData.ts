import type { Line, Replay, Request, Step } from './types'

export const step = (over: Partial<Step> = {}): Step => ({
  parent: 0,
  kind: 'action',
  name: 'Click',
  target: "getByRole('button')",
  start_ms: 0,
  end_ms: 100,
  open: false,
  error: '',
  before: 0,
  after: 0,
  near: false,
  point: null,
  source: [],
  log: [],
  ...over,
})

export const line = (over: Partial<Line> = {}): Line => ({
  at_ms: 0,
  level: 'log',
  text: 'ready',
  where: '',
  uncaught: false,
  test: false,
  ...over,
})

export const request = (over: Partial<Request> = {}): Request => ({
  at_ms: 0,
  duration_ms: 10,
  method: 'GET',
  url: 'http://shop.test/api/cart',
  kind: 'fetch',
  status: 200,
  status_text: 'OK',
  failure: '',
  sent_bytes: -1,
  size_bytes: 512,
  timing: { dns: -1, connect: -1, tls: -1, send: 1, wait: 8, receive: 1 },
  ...over,
})

export const replay = (over: Partial<Replay> = {}): Replay => ({
  media: 'a'.repeat(32),
  tool: 'playwright',
  version: '1.66.1',
  browser: 'chromium',
  duration_ms: 1000,
  failed: 0,
  steps: [],
  pages: [],
  frames: [],
  console: [],
  requests: [],
  files: [],
  errors: [],
  missing: [],
  cut: [],
  ...over,
})
