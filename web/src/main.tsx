import { StrictMode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { Provider } from 'react-redux'
import { setupListeners } from '@reduxjs/toolkit/query'
import { setTransport } from './api/api'
import { createTransport, detectMode } from './api/transport'
import { App } from './app/App'
import { createStore } from './app/store'
import { syncRouteToStore } from './app/routeSync'
import { restoreScroll } from './app/scroll'
import { setRepo } from './app/uiSlice'
import { Boundary } from './ui/Boundary'
import { CrashState } from './ui/CrashState'
import { setRemote } from './app/workspaceSlice'
import { firstRepoOf, orgsOf, resolveOrg } from './lib/workspace'
import './ui/tokens.css'
import './ui/base.css'
import './ui/kit.css'
import './ui/motion.css'

const mount = () => {
  const el = document.getElementById('root')
  return el ? createRoot(el) : null
}

const boot = async (root: Root) => {
  const config = await detectMode()
  setTransport(createTransport(config.mode))
  const store = createStore()
  setupListeners(store.dispatch)
  const org = resolveOrg(orgsOf(config.repos), '', store.getState().workspace.prefs.org)
  store.dispatch(setRepo(firstRepoOf(config.repos, org) || (config.repos[0] ?? '')))
  store.dispatch(setRemote(config.preferences === true))
  syncRouteToStore(store)
  restoreScroll()
  root.render(
    <StrictMode>
      <Boundary fallback={({ error }) => <CrashState error={error} scope="app" />}>
        <Provider store={store}>
          <App config={config} />
        </Provider>
      </Boundary>
    </StrictMode>,
  )
}

const root = mount()
if (root)
  boot(root).catch((error: unknown) => {
    root.render(<CrashState error={error} scope="app" />)
  })
