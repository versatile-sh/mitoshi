import { useEffect } from 'react'
import { href, type AlertingTab } from '../../app/route'
import { usePlaceQuery } from '../fleet/usePlaceQuery'

export type OpenAt = { id: string | null; fresh: boolean }

/** What the address opens beside the list: one thing by its name, or the form of a new one. */
export const useOpenAt = (): OpenAt => {
  const [query] = usePlaceQuery()
  return { id: query.get('open'), fresh: query.has('new') }
}

/** The address of one thing of a list of Alerting, opened beside that list. */
export const openHref = (tab: AlertingTab, id: string): string =>
  `${href({ name: 'alerting', tab })}?open=${encodeURIComponent(id)}`

/** The address that opens the form of a new rule or a new sink. */
export const newHref = (tab: AlertingTab): string => `${href({ name: 'alerting', tab })}?new=1`

/** Brings the row of what the address opens into the view of its list, for a link that comes from elsewhere or something that was just made. */
export const useRowInView = (id: string | null): void => {
  useEffect(
    function showOpenRow() {
      if (id !== null) document.querySelector('.al-row.is-open')?.scrollIntoView({ block: 'nearest' })
    },
    [id],
  )
}
