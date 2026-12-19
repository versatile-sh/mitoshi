import { useAppDispatch } from '../app/hooks'
import { setDrawer } from '../app/uiSlice'
import { Button } from '../ui'
import { useConfig } from '../app/config'
import { AssistantButton } from '../features/assistant/AssistantButton'
import { HelpButton } from '../features/help/HelpButton'
import { Breadcrumbs } from './Breadcrumbs'
import { PaletteTrigger } from './PaletteTrigger'
import { RefreshControl } from './RefreshControl'
import { sessionOf } from './session'
import { TimeRangePicker } from './TimeRangePicker'

export const TopBar = ({ menu }: { menu: boolean }) => {
  const dispatch = useAppDispatch()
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
      <div className="topbar-tools">
        <PaletteTrigger />
        <TimeRangePicker />
        <RefreshControl />
        {ai ? <AssistantButton /> : null}
        <HelpButton />
      </div>
    </header>
  )
}
