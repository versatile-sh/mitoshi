import { isValidElement, type ReactElement, type ReactNode } from 'react'
import { describe, expect, it } from 'vite-plus/test'
import type { RepoTab } from '../../app/route'
import { RepoHeader } from './RepoHeader'
import { RepoScope } from './RepoScope'

type Props = { children?: ReactNode; role?: string; repo?: string }

const find = (node: ReactNode, match: (el: ReactElement<Props>) => boolean): ReactElement<Props> | null => {
  if (Array.isArray(node)) {
    for (const child of node) {
      const hit = find(child, match)
      if (hit) return hit
    }
    return null
  }
  if (!isValidElement<Props>(node)) return null
  return match(node) ? node : find(node.props.children, match)
}

const scope = (repo: string, tab: RepoTab) => {
  const root = RepoScope({ repo, tab })
  const header = find(root, (el) => el.type === RepoHeader)
  const body = find(root, (el) => el.props.role === 'tabpanel')
  if (!isValidElement<Props>(root) || !header || !body) throw new Error('the scope lost a part')
  return { root, header, body }
}

describe('the repository scope', () => {
  it('keeps its frame and header in place when the repository changes', () => {
    const a = scope('acme/web', 'overview')
    const b = scope('acme/api', 'overview')
    expect(b.root.type).toBe(a.root.type)
    expect(b.root.key).toBe(a.root.key)
    expect(b.header.key).toBe(a.header.key)
    expect(b.header.props.repo).toBe('acme/api')
  })

  it('starts the body again for another repository or another tab, and only then', () => {
    const base = scope('acme/web', 'overview').body.key
    expect(scope('acme/web', 'overview').body.key).toBe(base)
    expect(scope('acme/api', 'overview').body.key).not.toBe(base)
    expect(scope('acme/web', 'pipelines').body.key).not.toBe(base)
  })
})
