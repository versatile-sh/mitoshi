import { afterEach, describe, expect, it } from 'vite-plus/test'
import { branchWeb, commitWeb, repoWeb, setGitHubWeb } from './githubWeb'

describe('repoWeb', () => {
  it('keeps the server a run was read from', () => {
    expect(repoWeb({ repo: 'o/r', url: 'https://git.example.com/o/r/actions/runs/9' })).toBe(
      'https://git.example.com/o/r',
    )
  })

  it('is github.com for a run without an address', () => {
    expect(repoWeb({ repo: 'o/r' })).toBe('https://github.com/o/r')
  })

  describe('when the server says that its GitHub is another one', () => {
    afterEach(() => setGitHubWeb())

    it('is there for a run without an address, and where the run came from otherwise', () => {
      setGitHubWeb('https://git.example.com')
      expect(repoWeb({ repo: 'o/r' })).toBe('https://git.example.com/o/r')
      expect(repoWeb({ repo: 'o/r', url: 'https://old.example.com/o/r/actions/runs/9' })).toBe(
        'https://old.example.com/o/r',
      )
    })

    it('stays github.com when it says nothing', () => {
      setGitHubWeb(undefined)
      expect(repoWeb({ repo: 'o/r' })).toBe('https://github.com/o/r')
    })
  })
})

describe('the addresses of a run', () => {
  it('lead to its commit and to its branch, with the slashes of the name kept', () => {
    expect(commitWeb({ repo: 'o/r' }, 'abc')).toBe('https://github.com/o/r/commit/abc')
    expect(branchWeb({ repo: 'o/r' }, 'fix/a#1')).toBe('https://github.com/o/r/tree/fix/a%231')
  })
})
