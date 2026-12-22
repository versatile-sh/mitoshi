import { Drawer, DrawerHead } from '../../ui'
import { closeSetup, dismissSetup } from './setupState'
import { SetupSteps } from './SetupSteps'
import { progressOf } from './steps'
import { useSetup } from './useSetup'

const finish = (): void => {
  dismissSetup()
  closeSetup()
}

const Guide = () => {
  const setup = useSetup()
  const { done, total } = progressOf(setup.steps)
  return (
    <div className="drawer-frame">
      <DrawerHead
        title="Set up Mitoshi"
        sub={`${done} of ${total} done. Each step checks itself.`}
        closeLabel="Close the setup guide"
        onClose={closeSetup}
      />
      <div className="drawer-body">
        <SetupSteps setup={setup} onFinish={finish} />
      </div>
    </div>
  )
}

/** The setup guide over the page it was opened from, which stays as it was. */
export const SetupDrawer = ({ open }: { open: boolean }) => (
  <Drawer open={open} onClose={closeSetup} label="Set up Mitoshi" side="end" className="setup-drawer">
    <Guide />
  </Drawer>
)
