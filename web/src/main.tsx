import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Provider } from 'react-redux'
import { setTransport } from './api/api'
import { createTransport, detectMode } from './api/transport'
import { App } from './app/App'
import { createStore } from './app/store'
import { syncRouteToStore } from './app/routeSync'
import { restoreScroll } from './app/scroll'
import { setRepo } from './app/uiSlice'
import { setRemote } from './app/workspaceSlice'
import { firstRepoOf, orgsOf, resolveOrg } from './lib/workspace'
import './ui/tokens.css'
import './ui/base.css'
import './ui/kit.css'
import './ui/motion.css'

const boot = async () => {
  const config = await detectMode()
  setTransport(createTransport(config.mode))
  const store = createStore()
  const org = resolveOrg(orgsOf(config.repos), '', store.getState().workspace.prefs.org)
  store.dispatch(setRepo(firstRepoOf(config.repos, org) || (config.repos[0] ?? '')))
  store.dispatch(setRemote(config.preferences === true))
  syncRouteToStore(store)
  restoreScroll()
  const root = document.getElementById('root')
  if (!root) return
  createRoot(root).render(
    <StrictMode>
      <Provider store={store}>
        <App config={config} />
      </Provider>
    </StrictMode>,
  )
}

void boot()
