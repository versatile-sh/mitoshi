import type { Ref } from 'react'
import { useAppDispatch, useCurrentRoute } from '../app/hooks'
import { setDrawer } from '../app/uiSlice'
import { Button } from '../ui'
import { useConfig } from '../app/config'
import { AssistantButton } from '../features/assistant/AssistantButton'
import type { FirstRead } from '../features/fleet/firstRead'
import { HelpButton } from '../features/help/HelpButton'
import { Breadcrumbs } from './Breadcrumbs'
import { readsTimeRange } from './layout'
import { PaletteTrigger } from './PaletteTrigger'
import { RefreshControl } from './RefreshControl'
import { sessionOf } from './session'
import { TimeRangePicker } from './TimeRangePicker'

type TopBarProps = {
  menu: boolean
  read: FirstRead | null
  slot: Ref<HTMLDivElement>
}

/** The one bar above every page: its name, what the page puts beside it, and the controls that hold for the whole portal. */
export const TopBar = ({ menu, read, slot }: TopBarProps) => {
  const dispatch = useAppDispatch()
  const route = useCurrentRoute()
  const { ai } = sessionOf(useConfig())
  return (
    <header className="topbar">
      {menu ? (
        <Button
          variant="ghost"
          icon="menu"
          aria-label="Open menu"
          onClick={() => dispatch(setDrawer(true))}
        />
      ) : null}
      <Breadcrumbs />
      <div className="topbar-page" ref={slot} />
      <div className="topbar-tools">
        {menu ? <PaletteTrigger /> : null}
        {readsTimeRange(route) ? <TimeRangePicker /> : null}
        <RefreshControl read={read} />
        {ai ? <AssistantButton /> : null}
        <HelpButton />
      </div>
    </header>
  )
}
