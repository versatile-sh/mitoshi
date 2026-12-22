export type PolicyEffect = 'allow' | 'deny'

export type Condition = { label: string; values: string[] }

export type PolicyRule = {
  id: string
  effect: PolicyEffect
  subject: Condition[]
  resource: Condition[]
  actions: string[]
}

export type RoleRow = { name: string; actions: string[] }

export type Policy = { roles: RoleRow[]; rules: PolicyRule[] }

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

export type Access = {
  providers: ProviderRow[]
  bindings: BindingRow[]
  users: UserRow[]
  policy: Policy | null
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
