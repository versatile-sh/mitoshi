import { createHash } from 'node:crypto'
import { mkdirSync, readdirSync, readFileSync, renameSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { extname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { brotliCompress, constants } from 'node:zlib'

const QUALITY = 11
const root = fileURLToPath(new URL('../static/', import.meta.url))
const kept = fileURLToPath(new URL('../node_modules/.cache/brotli/', import.meta.url))
const kinds = new Set(['.html', '.js', '.mjs', '.css', '.json', '.svg', '.txt', '.webmanifest'])
const compress = promisify(brotliCompress)

const walk = (dir) =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    return statSync(path).isDirectory() ? walk(path) : [path]
  })

mkdirSync(kept, { recursive: true })
const had = new Set(readdirSync(kept))
const used = new Set()

/** The compressed form of a file, taken from the build before this one when the file has not changed since. */
const compressed = async (data) => {
  const name = `${createHash('sha256').update(data).digest('hex')}.${QUALITY}.${process.versions.brotli}`
  const path = join(kept, name)
  used.add(name)
  if (had.has(name)) return readFileSync(path)
  const br = await compress(data, {
    params: {
      [constants.BROTLI_PARAM_QUALITY]: QUALITY,
      [constants.BROTLI_PARAM_SIZE_HINT]: data.length,
    },
  })
  writeFileSync(`${path}.part`, br)
  renameSync(`${path}.part`, path)
  return br
}

const written = await Promise.all(
  walk(root)
    .filter((file) => kinds.has(extname(file).toLowerCase()))
    .map(async (file) => {
      const data = readFileSync(file)
      if (data.length <= 512) return false
      const br = await compressed(data)
      if (br.length >= data.length) return false
      writeFileSync(`${file}.br`, br)
      return true
    }),
)
const fresh = [...used].filter((name) => !had.has(name)).length
for (const name of had) if (!used.has(name)) rmSync(join(kept, name), { force: true })
console.log(`brotli: ${written.filter(Boolean).length} files, ${fresh} compressed anew`)
