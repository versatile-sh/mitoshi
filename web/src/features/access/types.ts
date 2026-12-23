export type BindingKind = 'group' | 'github_team' | 'github_org' | 'email_domain'

export type BindingRow = {
  provider: string
  kind: BindingKind
  value: string
  role: string
  repos: string[]
  withoutGitHub: boolean
}

export type GrantRow = { role: string; repos: string[]; source: string; withoutGitHub: boolean }

export type ProviderRow = { id: string; kind: string; name: string; url: string }

export type UserRow = {
  login: string
  sub: string
  email: string
  provider: string
  roles: string[]
  grants: GrantRow[]
  since: string
  withoutGitHub: boolean
}

/** A person of a sign-in provider and the GitHub account they linked; `provider` is empty when no provider of the configuration has the issuer. */
export type LinkRow = { login: string; provider: string; issuer: string; sub: string; since: string }

/** The newest links, and whether there are more of them. */
export type Links = { rows: LinkRow[]; more: boolean }

export type Access = {
  providers: ProviderRow[]
  bindings: BindingRow[]
  users: UserRow[]
  roleNames: string[]
  editable: boolean
  persistent: boolean
  version: number
  appReads: boolean
}

export type DecisionRow = { action: string; allow: boolean; rule: string }

export type Resolution = {
  grants: GrantRow[]
  roles: string[]
  access: boolean
  decisions: DecisionRow[]
  note: string
}

export type ResolveArgs = {
  provider: string
  login: string
  email: string
  emailVerified: boolean
  group: string
  team: string
  org: string
  repo: string
}
