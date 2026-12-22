import { panelRegistry } from './panels'
import type { PanelSpec } from './types'
import '../prs/prs.css'

/** The panels an operator laid out under `dashboard.panels`, in their order and their spans. */
export const Dashboard = ({ panels }: { panels: readonly PanelSpec[] }) => (
  <div className="panel-grid">
    {panels.map((spec) => {
      const Panel = panelRegistry[spec.type]
      return (
        <div key={spec.id} className={`panel panel-${spec.type}`} style={{ ['--span' as string]: spec.span }}>
          <Panel spec={spec} />
        </div>
      )
    })}
  </div>
)
