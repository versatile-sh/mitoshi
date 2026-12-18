import { useAppDispatch } from '../app/hooks'
import { setDrawer } from '../app/uiSlice'
import { Button } from '../ui'
import { HelpButton } from '../features/help/HelpButton'
import { Breadcrumbs } from './Breadcrumbs'
import { RefreshControl } from './RefreshControl'
import { SearchTrigger } from './SearchTrigger'
import { TimeRangePicker } from './TimeRangePicker'

export const TopBar = ({ menu }: { menu: boolean }) => {
  const dispatch = useAppDispatch()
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
        <SearchTrigger />
        <TimeRangePicker />
        <RefreshControl />
        <HelpButton />
      </div>
    </header>
  )
}
