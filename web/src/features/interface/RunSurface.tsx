import type { RunKey } from '../../api/api'
import { runHref, type TestsFocus } from '../../app/route'
import type { E2EReport } from '../e2e/types'
import type { RunRoute } from '../run/tabs'
import './interface.css'
import type { SurfaceProps } from './parts'
import { RunAccess } from './RunAccess'
import { RunInterface } from './RunInterface'
import { ACCESSIBILITY } from './sources'

type RunSurfaceProps = {
  source: string
  run: RunKey
  route: RunRoute
  report: E2EReport | undefined
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
}

/** The view Interface or Accessibility of the Tests tab, by the `source` that the tab shows. */
export const RunSurface = ({ source, run, route, report, focus, onFocus }: RunSurfaceProps) => {
  const props: SurfaceProps = {
    run,
    report,
    focus,
    onFocus: (next) => onFocus({ ...next, tool: source }),
    link: (next) => runHref(route, { tab: 'tests', tests: { tool: source, ...next } }),
  }
  return source === ACCESSIBILITY ? <RunAccess {...props} /> : <RunInterface {...props} />
}
