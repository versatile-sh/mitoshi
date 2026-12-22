const { readFileSync } = require('node:fs')
const { createServer } = require('node:http')
const { join } = require('node:path')

const pages = { '/rating': 'rating.html' }

createServer(({ url }, response) => {
  response.writeHead(200, { 'content-type': 'text/html; charset=utf-8' })
  response.end(readFileSync(join(__dirname, pages[url] ?? 'page.html')))
}).listen(4173, '127.0.0.1')
