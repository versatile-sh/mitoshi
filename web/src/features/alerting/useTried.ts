import { skipToken } from '@reduxjs/toolkit/query'
import { useEffect, useRef, useState } from 'react'
import { pendingPoll } from '../../api/api'
import { withAsking } from '../../api/quiet'
import { fieldErrors } from '../settings/model'
import { useAlertEffectQuery, useDraftEffectQuery } from './api'
import { triedDraft, triedNothing, triedNow, type Tried } from './effect'
import type { AlertDraft } from './types'

const SETTLE_MS = 300

const useSettled = (draft: AlertDraft | null): AlertDraft | null => {
  const [settled, setSettled] = useState(draft)
  const latest = useRef(draft)
  const key = JSON.stringify(draft)
  useEffect(() => {
    latest.current = draft
  })
  useEffect(
    function waitForAPause() {
      const timer = setTimeout(() => setSettled(latest.current), SETTLE_MS)
      return () => clearTimeout(timer)
    },
    [key],
  )
  return settled
}

export type Trying = {
  tried: Tried
  /** True while the answer about the draft is on its way. */
  asking: boolean
  /** What the server cannot use of the draft, by its path. */
  errors: Record<string, string>
}

export type TryOptions = {
  /** What to say when there is nothing to try. */
  instead?: string
  /** True while the draft holds a value that nobody can use. */
  wrong?: boolean
}

/** What a rule says about the last runs: the one in force, or a draft of it, asked again a moment after the last change. */
export const useTried = (
  id: string,
  draft: AlertDraft | null,
  { instead = '', wrong = false }: TryOptions = {},
): Trying => {
  const { data: effect } = useAlertEffectQuery()
  const settled = useSettled(wrong ? null : draft)
  const [pending, setPending] = useState(0)
  const { data, error, asking } = useDraftEffectQuery(settled ?? skipToken, {
    ...pendingPoll(pending),
    selectFromResult: withAsking,
  })
  const left = (settled && data?.pending) || 0
  if (left !== pending) setPending(left)
  if (wrong) return { tried: triedNothing(effect), asking: false, errors: {} }
  if (!draft || !settled || (!data && !error))
    return { tried: triedNow(effect, id, instead), asking: draft !== null, errors: {} }
  if (error) return { tried: triedNothing(effect), asking, errors: fieldErrors(error) }
  return data
    ? { tried: triedDraft(data), asking, errors: {} }
    : { tried: triedNothing(effect), asking, errors: {} }
}
