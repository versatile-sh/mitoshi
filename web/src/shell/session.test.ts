import { describe, expect, it } from 'vite-plus/test'
import { sessionOf } from './session'

describe('sessionOf', () => {
  it('marks a person who reads without a GitHub account, so that no picture is asked from GitHub', () => {
    const got = sessionOf({
      mode: 'server',
      repos: [],
      user: '00u1',
      linked: false,
      without_github: true,
      roles: ['viewer'],
    })
    expect(got).toMatchObject({
      name: '00u1',
      signedIn: true,
      onGitHub: false,
      mayLink: true,
      isAdmin: false,
    })
  })
  it('keeps a GitHub login as before', () => {
    const got = sessionOf({ mode: 'server', repos: [], user: 'ada', linked: true })
    expect(got).toMatchObject({ name: 'ada', signedIn: true, onGitHub: true, mayLink: false })
  })
  it('asks a company account without any opening to link', () => {
    const got = sessionOf({ mode: 'server', repos: [], user: 'sso', linked: false })
    expect(got).toMatchObject({ name: 'Link your account', signedIn: false, onGitHub: false, mayLink: false })
  })
})
