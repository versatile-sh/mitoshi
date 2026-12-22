import { isPlainRecord } from '../../lib/record'
import { list, num, str, texts, type Json } from '../../model/read'
import type {
  AccountList,
  ApiToken,
  IssuedToken,
  ServiceAccount,
  TokenLimits,
  TokenList,
  TokenScope,
  TokenStatus,
} from './types'

export const tokenScopes: TokenScope[] = ['read', 'ingest', 'metrics', 'admin']

const scopesOf = (v: unknown): TokenScope[] => tokenScopes.filter((s) => texts(v).includes(s))

const statusOf = (v: unknown): TokenStatus | null =>
  v === 'active' || v === 'expired' || v === 'revoked' ? v : null

const stampOrNull = (v: unknown): string | null => str(v) || null

const readToken = (v: Json): ApiToken | null => {
  const status = statusOf(v['status'])
  const kind = v['owner_kind']
  const id = str(v['id'])
  if (!status || !id || (kind !== 'user' && kind !== 'service')) return null
  return {
    id,
    name: str(v['name']),
    ownerKind: kind,
    owner: str(v['owner']),
    scopes: scopesOf(v['scopes']),
    repos: texts(v['repos']),
    hint: str(v['hint']),
    status,
    createdBy: str(v['created_by']),
    createdAt: str(v['created_at']),
    expiresAt: str(v['expires_at']),
    lastUsedAt: stampOrNull(v['last_used_at']),
    revokedAt: stampOrNull(v['revoked_at']),
  }
}

const readLimits = (v: unknown): TokenLimits => {
  const o = isPlainRecord(v) ? v : {}
  return {
    defaultDays: num(o['default_days'], 90),
    maxDays: num(o['max_days'], 365),
    maxTokens: num(o['max_tokens'], 50),
    scopes: scopesOf(o['scopes']),
  }
}

/** Narrows a token listing; null when the body is not one, as on a server without API tokens. */
export const readTokenList = (body: unknown): TokenList | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['tokens'])) return null
  return {
    tokens: list(body['tokens'])
      .map(readToken)
      .filter((t): t is ApiToken => t !== null),
    limits: readLimits(body['limits']),
  }
}

/** Narrows a created token: its record and the secret, which the server sends once. */
export const readIssued = (body: unknown): IssuedToken | null => {
  if (!isPlainRecord(body)) return null
  const token = readToken(body)
  const secret = str(body['secret'])
  return token && secret ? { token, secret } : null
}

const readAccount = (v: Json): ServiceAccount | null => {
  const name = str(v['name'])
  const role = str(v['role'])
  if (!name || !role) return null
  return {
    name,
    role,
    description: str(v['description']),
    repos: texts(v['repos']),
    createdBy: str(v['created_by']),
    createdAt: str(v['created_at']),
  }
}

/** Narrows the service account listing; null when the body is not one. */
export const readAccountList = (body: unknown): AccountList | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['accounts'])) return null
  return {
    accounts: list(body['accounts'])
      .map(readAccount)
      .filter((a): a is ServiceAccount => a !== null),
    roles: texts(body['roles']),
  }
}

/** Narrows one service account. */
export const readAccountOne = (body: unknown): ServiceAccount | null =>
  isPlainRecord(body) ? readAccount(body) : null
