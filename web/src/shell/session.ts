import type { AppConfig } from '../model/types'

export type ModeLabel = 'local' | 'team' | 'demo'

export type Session = {
  name: string
  mode: ModeLabel
  isAdmin: boolean
  signedIn: boolean
  onGitHub: boolean
  mayLink: boolean
  ai: boolean
  adminAi: boolean
}

export const sessionOf = (c: AppConfig): Session => {
  const mode: ModeLabel = c.mode === 'server' ? 'team' : c.mode
  const user = c.user && c.user !== 'sso' ? c.user : null
  const roles = c.roles ?? []
  const fallback =
    mode === 'demo'
      ? 'Demo session'
      : mode === 'local'
        ? 'Local session'
        : c.user === 'sso'
          ? 'Link your account'
          : 'Signed out'
  return {
    name: user ?? fallback,
    mode,
    isAdmin: mode === 'demo' || roles.includes('admin') || roles.includes('auditor'),
    signedIn: user !== null,
    onGitHub: user !== null && c.linked !== false,
    mayLink: c.without_github === true,
    ai: c.features?.ai === true,
    adminAi: c.features?.ai === true && roles.includes('admin'),
  }
}

export const workspaceName = (mode: ModeLabel): string =>
  mode === 'demo' ? 'Demo workspace' : mode === 'local' ? 'Local workspace' : 'Team workspace'
