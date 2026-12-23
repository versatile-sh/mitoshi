import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { fillLink, runValues } from '../extensions/read'
import { testValues } from './derive'
import { IssueChoices, type EvidenceState } from './IssueMenu'
import { TestActions, TestMenu } from './TestMenu'
import { e2eTest } from './testData'
import type { JiraProject } from './types'

vi.stubGlobal('location', {
  pathname: '/',
  search: '',
  origin: 'https://ci.example.com',
  hostname: 'ci.example.com',
})

const test = e2eTest({ outcome: 'failed', title_path: ['pays'] })
const project: JiraProject = { site: 'https://jira.example.com', project: 10000, issue_type: 10004 }

const choices = (evidence: EvidenceState, jira: JiraProject | null = null): string =>
  renderToStaticMarkup(
    <IssueChoices
      facts={{ run: { repo: 'o/r' }, test, error: undefined, history: undefined, page: '' }}
      jira={jira}
      evidence={evidence}
      close={() => {}}
    />,
  )

const links = (markup: string): string[] =>
  [...markup.matchAll(/<a [^>]*href="([^"?]+)[^>]*>/g)].map(([tag, address]) => {
    expect(tag).toContain('target="_blank"')
    expect(tag).toContain('rel="noreferrer noopener"')
    return address ?? ''
  })

const menu = (repo: string, shown = test): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <TestActions
        run={{ repo, id: 9, attempt: 1 }}
        test={shown}
        attempts={[]}
        jira={null}
        evidence="closed"
        close={() => {}}
        onQuarantine={() => {}}
      />
    </Provider>,
  )

const drawn = (outcome: 'passed' | 'failed') =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <TestMenu
        run={{ repo: 'o/r', id: 9, attempt: 1 }}
        test={e2eTest({ outcome })}
        attempts={[]}
        jira={null}
        evidence="read"
      />
    </Provider>,
  )

const linkOf = (title_path: string[], spec: string) =>
  fillLink('https://a.example/{name}?suite={suite}&test={test}&file={file}', {
    ...runValues({ repo: 'o/r', id: 9, attempt: 1 }),
    ...testValues({ title_path, spec }),
  })

describe('the places of a new issue', () => {
  it('offers GitHub always and Jira only when the server names a project', () => {
    expect(links(choices('read'))).toEqual(['https://github.com/o/r/issues/new'])
    expect(choices('read')).not.toContain('Jira')
    expect(links(choices('read', project))).toEqual([
      'https://github.com/o/r/issues/new',
      'https://jira.example.com/secure/CreateIssueDetails!init.jspa',
    ])
  })

  it('says that nothing is sent, and why the error is missing', () => {
    expect(choices('read')).toContain('Nothing is sent until you submit it.</p>')
    expect(choices('closed')).toContain('leaves out the error, which needs the export permission.')
    expect(choices('unread')).toContain('leaves out the error, which could not be read.')
  })
})

describe('the menu of an opened test', () => {
  it('offers a quarantine only for a test that failed or is flaky', () => {
    expect(menu('o/r')).toContain('Quarantine this test')
    expect(menu('o/r', e2eTest({ outcome: 'flaky' }))).toContain('Quarantine this test')
    expect(menu('o/r', e2eTest({ outcome: 'passed' }))).not.toContain('Quarantine')
  })

  it('gives the link of an extension the test, its suite and its file', () => {
    expect(linkOf(['Cart', 'pays'], 'cart.spec.ts')).toBe(
      'https://a.example/r?suite=Cart&test=pays&file=cart.spec.ts',
    )
    expect(linkOf(['TestPays'], 'internal/cart')).toBe(
      'https://a.example/r?suite=internal%2Fcart&test=TestPays&file=internal%2Fcart',
    )
  })

  it('is absent when a test has nothing to offer', () => {
    expect(drawn('passed')).toBe('')
    expect(drawn('failed')).toContain('More about this test')
  })
})
