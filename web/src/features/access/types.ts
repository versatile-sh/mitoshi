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
