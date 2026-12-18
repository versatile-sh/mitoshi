import { useState } from 'react'
import { toProblem, type Problem } from '../../lib/problem'
import { usePatchSettingsMutation } from './api'
import { fieldErrors, type SettingsPatch } from './model'

export type Saver = {
  save: (patch: SettingsPatch) => Promise<boolean>
  saving: boolean
  errors: Record<string, string>
  problem: Problem | null
  notice: string
  clear: () => void
}

/** Sends a settings patch and keeps its field errors, its problem and its success notice. */
export const useSave = (): Saver => {
  const [run, state] = usePatchSettingsMutation()
  const [notice, setNotice] = useState('')
  const save = async (patch: SettingsPatch): Promise<boolean> => {
    setNotice('')
    const res = await run(patch)
    if ('error' in res) return false
    setNotice('Saved. The running server applied it.')
    return true
  }
  const errors = state.error ? fieldErrors(state.error) : {}
  const problem = state.error && Object.keys(errors).length === 0 ? toProblem(state.error) : null
  return { save, saving: state.isLoading, errors, problem, notice, clear: () => setNotice('') }
}
