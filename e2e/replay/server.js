const { readFile } = require('node:fs/promises')
const { createServer } = require('node:http')
const { extname, join } = require('node:path')

const site = join(__dirname, '../../web/e2e/replay/site')

const types = {
  '.html': 'text/html; charset=utf-8',
  '.css': 'text/css',
  '.js': 'text/javascript',
  '.svg': 'image/svg+xml',
}

const answers = {
  'GET /api/cart': {
    items: [
      { name: 'Morning green', note: '100 g tin', picture: '/green.svg', cents: 1250 },
      { name: 'Clay pot', note: 'Holds two cups', picture: '/pot.svg', cents: 3400 },
    ],
  },
  'POST /api/payments': { id: 'pay_1042' },
  'GET /api/payments/pay_1042': { state: 'pending' },
}

createServer(async ({ method, url }, response) => {
  const { pathname } = new URL(url, 'http://127.0.0.1')
  const answer = answers[`${method} ${pathname}`]
  if (answer) {
    response.writeHead(200, { 'content-type': 'application/json' })
    return response.end(JSON.stringify(answer))
  }
  const file = extname(pathname) ? pathname : `${pathname}.html`
  try {
    const raw = await readFile(join(site, file))
    response.writeHead(200, { 'content-type': types[extname(file)] ?? 'application/octet-stream' })
    response.end(raw)
  } catch {
    response.writeHead(404)
    response.end()
  }
}).listen(4173, '127.0.0.1')
