export type TokenScope = 'read' | 'ingest' | 'metrics' | 'admin'

export type TokenStatus = 'active' | 'expired' | 'revoked'

export type ApiToken = {
  id: string
  name: string
  ownerKind: 'user' | 'service'
  owner: string
  scopes: TokenScope[]
  repos: string[]
  hint: string
  status: TokenStatus
  createdBy: string
  createdAt: string
  expiresAt: string
  lastUsedAt: string | null
  revokedAt: string | null
}

export type TokenLimits = { defaultDays: number; maxDays: number; maxTokens: number; scopes: TokenScope[] }

export type TokenList = { tokens: ApiToken[]; limits: TokenLimits }

export type IssuedToken = { token: ApiToken; secret: string }

export type ServiceAccount = {
  name: string
  description: string
  role: string
  repos: string[]
  createdBy: string
  createdAt: string
}

export type AccountList = { accounts: ServiceAccount[]; roles: string[] }

export type TokenForm = { name: string; scopes: TokenScope[]; repos: string; days: number }

export type AccountForm = { name: string; description: string; role: string; repos: string }

export type TokenWire = { name: string; scopes: TokenScope[]; repos: string[]; expires_in_days: number }

export type AccountWire = { description: string; role: string; repos: string[] }
