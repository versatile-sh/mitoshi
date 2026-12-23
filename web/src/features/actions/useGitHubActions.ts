import { useState } from 'react'
import { useConfig } from '../../app/config'
import { useGithubActionsQuery, useSendGithubActionMutation } from './api'
import { failureMessage, gateOf, runGateOf, type Gate } from './derive'
import type { ActionBody, ActionPath, ActionStatus, Capabilities } from './types'

export type GitHubActions = {
  caps: Capabilities | undefined
  gate: Gate
  runGate: Gate
  busy: boolean
  status: ActionStatus | null
  clear: () => void
  run: (path: ActionPath, body: ActionBody, done: string) => Promise<boolean>
}

const DEMO_NOTE = 'This is the demo: nothing was changed on GitHub.'

/** The capabilities of one repository and a sender that audits nothing itself: the server does. In the demo nothing is sent. */
export const useGitHubActions = (repo: string, methods = false): GitHubActions => {
  const demo = useConfig().mode === 'demo'
  const { data: caps } = useGithubActionsQuery({ repo, methods })
  const [send, { isLoading }] = useSendGithubActionMutation()
  const [status, setStatus] = useState<ActionStatus | null>(null)
  const run: GitHubActions['run'] = async (path, body, done) => {
    if (demo) {
      setStatus({ kind: 'demo', message: DEMO_NOTE })
      return true
    }
    try {
      await send({ path, body }).unwrap()
      setStatus({ kind: 'done', message: done })
      return true
    } catch (error) {
      setStatus({ kind: 'error', message: failureMessage(error) })
      return false
    }
  }
  return {
    caps,
    gate: gateOf(caps),
    runGate: runGateOf(caps),
    busy: isLoading,
    status,
    clear: () => setStatus(null),
    run,
  }
}
