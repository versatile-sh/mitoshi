import { StrictMode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { Provider } from 'react-redux'
import { setupListeners } from '@reduxjs/toolkit/query'
import { keepAsking } from './api/again'
import { setTransport } from './api/api'
import { ConfigUnavailableError, createTransport, detectMode, SAMPLE_AT } from './api/transport'
import { place } from './app/address'
import { App } from './app/App'
import { Unreachable } from './app/Unreachable'
import { createStore } from './app/store'
import { syncRouteToStore } from './app/routeSync'
import { restoreScroll } from './app/scroll'
import { setRepo } from './app/uiSlice'
import { returnToPlaces, watchVersion } from './app/version'
import { warmWhileIdle } from './app/warm'
import { Boundary } from './ui/Boundary'
import { CrashState } from './ui/CrashState'
import './ui/styles.css'
import './ui/sdk/sdk.css'
import { registerOverlayProperties } from './ui/sdk/properties'
import { adoptOverlayStyles } from './ui/sdk/styles'
import { setRemote } from './app/workspaceSlice'
import { startTimeAt } from './lib/now'
import { setGitHubWeb } from './lib/githubWeb'
import { firstRepoOf, orgsOf, resolveOrg } from './lib/workspace'
import { returnToAsked } from './features/login/redirect'
import { setupFallback } from './features/setup/fallback'

const mount = () => {
  const el = document.getElementById('root')
  return el ? createRoot(el) : null
}

const splashPainted = (): Promise<void> =>
  new Promise((resolve) => {
    const done = () => resolve()
    requestAnimationFrame(() => setTimeout(done))
    setTimeout(done, 100)
  })

const boot = async (root: Root) => {
  const painted = splashPainted()
  const config = await detectMode().catch((error: unknown) => {
    if (!(error instanceof ConfigUnavailableError)) throw error
    const fallback = setupFallback(place())
    if (fallback) return fallback
    root.render(<Unreachable detail={error.message} onRetry={() => void start(root)} />)
    return null
  })
  if (!config) return
  await painted
  returnToAsked()
  setTransport(createTransport(config.mode))
  setGitHubWeb(config.github_web)
  startTimeAt(config.mode === 'demo' ? SAMPLE_AT : null)
  const store = createStore()
  setupListeners(store.dispatch)
  keepAsking(store)
  const org = resolveOrg(orgsOf(config.repos), {
    saved: store.getState().workspace.prefs.org,
    first: config.first_owner,
  })
  store.dispatch(setRepo(firstRepoOf(config.repos, org) || (config.repos[0] ?? '')))
  store.dispatch(setRemote(config.preferences === true))
  restoreScroll()
  returnToPlaces()
  watchVersion()
  syncRouteToStore(store)
  root.render(
    <StrictMode>
      <Boundary fallback={({ error }) => <CrashState error={error} scope="app" />}>
        <Provider store={store}>
          <App config={config} />
        </Provider>
      </Boundary>
    </StrictMode>,
  )
  warmWhileIdle()
}

const start = (root: Root): Promise<void> =>
  boot(root).catch((error: unknown) => {
    root.render(<CrashState error={error} scope="app" />)
  })

registerOverlayProperties()
adoptOverlayStyles()
const root = mount()
if (root) void start(root)
