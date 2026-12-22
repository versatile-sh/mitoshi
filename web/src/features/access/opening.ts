import type { BindingKind, BindingRow } from './types'

const FULL_NAME = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})\/[A-Za-z0-9._-]{1,100}$/

/** Whether a binding of this kind and provider may work for people who have no GitHub account. */
export const mayOpen = (kind: BindingKind, providerKind: string): boolean =>
  providerKind !== '' && providerKind !== 'github' && (kind === 'group' || kind === 'email_domain')

/** What is still wrong with a binding that needs no GitHub account; null when it may be added, or needs one. */
export const openingProblem = (b: BindingRow, appReads: boolean): string | null => {
  if (!b.withoutGitHub) return null
  if (b.role === 'auditor')
    return b.repos.length > 0 ? 'An auditor reads the audit log only. Leave the repositories empty.' : null
  if (b.role !== 'viewer') return 'Choose viewer or auditor. The other roles need a GitHub account.'
  if (!appReads)
    return 'This server has no GitHub App, which has to read the repositories. Set github.app_id.'
  const bad = b.repos.find((r) => !FULL_NAME.test(r))
  if (bad !== undefined) return `Write each repository in full, as in acme/site. ${bad} is not a full name.`
  return b.repos.length === 0 ? 'Name each repository in full, as in acme/site.' : null
}
