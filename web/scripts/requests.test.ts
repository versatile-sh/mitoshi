import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { beforeAll, describe, expect, it } from 'vite-plus/test'
import { type AppRequest, requestsOf } from './requests.ts'

type Param = { max?: number }
type Table = {
  params: Record<string, Param>
  reads: Record<string, { takes: string[]; own?: Record<string, Param> }>
}

const here = (path: string): string => fileURLToPath(new URL(path, import.meta.url))
const table = JSON.parse(readFileSync(here('../../internal/server/query/reads.json'), 'utf8')) as Table

const PATH_FROM_THE_CALLER = [
  'src/features/assistant/api.ts',
  'src/features/e2e/ListBar.tsx',
  'src/features/e2e/csv.tsx',
]

describe('the requests of the app', () => {
  let requests: AppRequest[] = []

  beforeAll(() => {
    requests = requestsOf(here('..'))
  }, 120_000)

  const wrong = (judge: (path: string, request: AppRequest) => readonly string[]): string[] =>
    requests.flatMap((r) =>
      (r.paths ?? []).flatMap((p) => judge(p, r).map((text) => `${r.file}: ${p} ${text}`)),
    )

  it('are found', () => {
    expect(requests.length).toBeGreaterThan(80)
  })

  it('say where they go, but for the few that a caller sends somewhere', () => {
    const unknown = requests.filter((r) => r.paths === null).map((r) => r.file)
    expect(unknown.sort()).toEqual(PATH_FROM_THE_CALLER)
  })

  it('go to a read that the server has', () => {
    expect(wrong((p) => (table.reads[`/api/${p}`] ? [] : ['is no read of the server']))).toEqual([])
  })

  it('name only parameters that the read takes', () => {
    const extra = wrong((p, { names }) => {
      const takes = table.reads[`/api/${p}`]?.takes ?? names
      return names.filter((n) => !takes.includes(n)).map((n) => `does not take ${n}`)
    })
    expect(extra).toEqual([])
  })

  it('never ask for more than the read gives', () => {
    const above = wrong((p, { numbers }) =>
      Object.entries(numbers).flatMap(([name, n]) => {
        const max = table.reads[`/api/${p}`]?.own?.[name]?.max ?? table.params[name]?.max ?? n
        return n > max ? [`takes ${name} up to ${max}, not ${n}`] : []
      }),
    )
    expect(above).toEqual([])
  })
})
