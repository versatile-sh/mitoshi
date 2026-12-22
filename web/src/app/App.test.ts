import { isValidElement, type ReactElement } from 'react'
import { describe, expect, it } from 'vite-plus/test'
import { RoutePage } from './App'
import { parseRoute, repoTabs } from './route'

const open = (hash: string): ReactElement => {
  const node = RoutePage({ route: parseRoute(hash), mode: 'server' })
  if (!isValidElement(node)) throw new Error(`no page for ${hash}`)
  return node
}

describe('the page of a route', () => {
  it('keeps the scope mounted when the repository changes', () => {
    const a = open('#/r/acme/web')
    const b = open('#/r/acme/api')
    expect(b.type).toBe(a.type)
    expect(b.key).toBe(a.key)
    expect(a.key).toBeNull()
  })

  it('keeps the scope mounted when the tab changes', () => {
    const keys = repoTabs.map((tab) => open(`#/r/acme/web/${tab}`))
    for (const page of keys) {
      expect(page.type).toBe(keys[0]?.type)
      expect(page.key).toBeNull()
    }
  })

  it('mounts a new page for another run, pull request or kind of page', () => {
    const run = open('#/run/acme/web/10/1')
    expect(open('#/run/acme/web/11/1').key).not.toBe(run.key)
    expect(open('#/run/acme/web/10/2').key).not.toBe(run.key)
    expect(open('#/run/acme/api/10/1').key).not.toBe(run.key)
    expect(open('#/run/acme/web/10/1?tab=jobs&job=3').key).toBe(run.key)
    expect(open('#/pr/acme/web/4').key).not.toBe(open('#/pr/acme/web/5').key)
    expect(open('#/r/acme/web').type).not.toBe(open('#/repos').type)
  })
})
