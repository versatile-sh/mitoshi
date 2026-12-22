import { readFile } from 'node:fs/promises'
import { createServer, type Server, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'
import { extname } from 'node:path'

const TYPES: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.css': 'text/css',
  '.js': 'text/javascript',
  '.svg': 'image/svg+xml',
  '.woff2': 'font/woff2',
}

const SHARED: Record<string, string> = {
  '/shop-sans.woff2': '../../public/fonts/noto-sans-latin-400-normal.woff2',
  '/mitoshi-replay.js': '../../public/replay/mitoshi-replay.js',
}

const TELL_RUNNER = '<head><script>parent.loading?.(window)</script>'

const CART = [
  { name: 'Morning green', note: '100 g tin', picture: '/green.svg', cents: 1250 },
  { name: 'Clay pot', note: 'Holds two cups', picture: '/pot.svg', cents: 3400 },
]

type Payment = { status?: number; state?: string }

const json = (response: ServerResponse, status: number, body: unknown) => {
  response.writeHead(status, { 'content-type': 'application/json' })
  response.end(JSON.stringify(body))
}

const files = async (path: string, response: ServerResponse) => {
  const file = SHARED[path] ?? `./site${extname(path) === '' ? `${path}.html` : path}`
  try {
    const raw = await readFile(new URL(file, import.meta.url))
    const page = extname(file) === '.html' && path !== '/runner'
    response.writeHead(200, {
      'content-type': TYPES[extname(file)] ?? 'application/octet-stream',
      'cache-control': page || path === '/runner' ? 'no-store' : 'max-age=60',
    })
    response.end(page ? raw.toString().replace('<head>', TELL_RUNNER) : raw)
  } catch {
    json(response, 404, { error: 'not found' })
  }
}

/** Serves the sample pages on a free port and answers their requests; `paid` says how the check of a payment ends, `asked` holds every path that was asked for. */
export const serveSite = async (paid: () => Payment = () => ({ state: 'pending' })) => {
  const asked: string[] = []
  const server: Server = createServer((request, response) => {
    const { pathname } = new URL(request.url ?? '/', 'http://localhost')
    asked.push(`${request.method} ${pathname}`)
    if (pathname === '/api/cart') return json(response, 200, { items: CART })
    if (pathname === '/api/payments' && request.method === 'POST')
      return json(response, 202, { id: 'pay_1042' })
    if (pathname.startsWith('/api/payments/')) {
      const { status = 200, ...body } = paid()
      return json(response, status, body)
    }
    return void files(pathname, response)
  })
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  const { port } = server.address() as AddressInfo
  return { url: `http://127.0.0.1:${port}`, asked, close: () => server.close() }
}
