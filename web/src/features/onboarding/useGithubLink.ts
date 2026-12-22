import { useEffect, useState } from 'react'
import { poll } from '../../api/api'
import { useGithubStatusQuery } from './api'

const WAIT_MS = 3_000

/** How GitHub is connected. While it is not, it is asked again every few seconds, and the page opens anew once a sign-in was noticed. */
export const useGithubLink = ({ skip = false }: { skip?: boolean } = {}) => {
  const [waiting, setWaiting] = useState(false)
  const status = useGithubStatusQuery(undefined, { skip, ...(waiting ? poll(WAIT_MS) : {}) })
  const connected = status.data?.connected
  if (connected === false && !waiting) setWaiting(true)
  const signedIn = waiting && connected === true
  useEffect(() => {
    if (signedIn) location.reload()
  }, [signedIn])
  return status
}
