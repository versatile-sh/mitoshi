import { describe, expect, it } from 'vite-plus/test'
import { githubHash } from './githubLink'

const run = 'https://github.com/versatile-sh/mitoshi/actions/runs/50659250871'

describe('githubHash', () => {
  it('goes to a run at attempt 0', () => {
    expect(githubHash(run)).toBe('#/run/versatile-sh/mitoshi/50659250871/0')
  })
  it('goes to the attempt of a run', () => {
    expect(githubHash(`${run}/attempts/3`)).toBe('#/run/versatile-sh/mitoshi/50659250871/3')
  })
  it('goes to the jobs tab with the job selected', () => {
    expect(githubHash(`${run}/job/9876543`)).toBe(
      '#/run/versatile-sh/mitoshi/50659250871/0?tab=jobs&job=9876543',
    )
  })
  it('goes to a pull request', () => {
    expect(githubHash('https://github.com/o/r/pull/712')).toBe('#/pr/o/r/712')
    expect(githubHash('https://github.com/o/r/pull/712/files')).toBe('#/pr/o/r/712')
  })
  it('goes to a repository', () => {
    expect(githubHash('https://github.com/o/r')).toBe('#/r/o/r')
    expect(githubHash('https://github.com/o/r/issues/4')).toBe('#/r/o/r')
    expect(githubHash('https://github.com/o/r.git')).toBe('#/r/o/r')
  })
  it('goes to the runs of a repository for the actions page', () => {
    expect(githubHash('https://github.com/o/r/actions')).toBe('#/r/o/r/runs')
    expect(githubHash('https://github.com/o/r/actions/workflows/ci.yml')).toBe('#/r/o/r/runs')
  })
  it('accepts no scheme, a trailing slash, a query, a hash and extra segments', () => {
    expect(githubHash('github.com/o/r/actions/runs/5/')).toBe('#/run/o/r/5/0')
    expect(githubHash('www.github.com/o/r/actions/runs/5?pr=1')).toBe('#/run/o/r/5/0')
    expect(githubHash(`http://github.com/o/r/actions/runs/5#summary`)).toBe('#/run/o/r/5/0')
    expect(githubHash(`  ${run}/extra/segments  `)).toBe('#/run/versatile-sh/mitoshi/50659250871/0')
    expect(githubHash(`${run}/job/7?pr=3`)).toBe('#/run/versatile-sh/mitoshi/50659250871/0?tab=jobs&job=7')
  })
  it('rejects other hosts, incomplete links and garbage', () => {
    for (const text of [
      '',
      'ci #69',
      'https://gitlab.com/o/r',
      'https://github.com',
      'https://github.com/o',
      'https://github.com.evil.io/o/r',
      'https://notgithub.com/o/r',
      'https://github.com/o/r extra words',
      'https://github.com/o/<r>',
      '%%%',
    ])
      expect(githubHash(text)).toBeNull()
  })
})
