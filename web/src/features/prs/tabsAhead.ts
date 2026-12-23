import { useEffect, useEffectEvent } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { whenIdle } from '../../lib/idle'
import { readTabs } from './api'
import type { PrSummary } from './types'

/** Reads the runs and the files of a pull request once its page is on screen and the browser is idle, so that their tabs open with them. GitHub is asked only for what the server does not hold. */
export const useTabsAhead = (pr: PrSummary | undefined): void => {
  const dispatch = useAppDispatch()
  const read = useEffectEvent(() => {
    if (pr) dispatch(readTabs(pr))
  })
  const opened = pr ? `${pr.repo}#${pr.number}@${pr.head_sha}` : ''
  useEffect(
    function readTheOtherTabs() {
      return opened ? whenIdle(() => read()) : undefined
    },
    [opened],
  )
}
