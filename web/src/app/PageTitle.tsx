import { useEffect } from 'react'
import { useRunQuery } from '../api/api'
import type { Route } from './route'
import { titleOf } from './title'

const NO_RUN = { repo: '', id: 0, attempt: 0 }

/** Keeps the document title in step with the route; a run page names its workflow once the run is loaded. */
export const PageTitle = ({ route }: { route: Route }) => {
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : null
  const { currentData } = useRunQuery(key ?? NO_RUN, { skip: key === null })
  const title = titleOf(route, currentData?.run.workflow)
  useEffect(
    function syncDocumentTitle() {
      document.title = title
    },
    [title],
  )
  return null
}
