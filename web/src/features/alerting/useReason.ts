import { useLock } from '../settings/lock'
import type { AlertingView } from './types'

const sentence = (text: string): string => {
  const said = text.trim()
  return said === '' ? '' : `${said.charAt(0).toUpperCase()}${said.slice(1)}${said.endsWith('.') ? '' : '.'}`
}

/** Why this person cannot change the rules or the sinks on this page; empty when they can. */
export const useReason = (view: AlertingView, what: 'rules' | 'sinks'): string =>
  useLock(
    view.edit === undefined
      ? 'Only an administrator of this server can change this.'
      : sentence((what === 'rules' ? view.edit.rules_reason : view.edit.sinks_reason) ?? ''),
  )
