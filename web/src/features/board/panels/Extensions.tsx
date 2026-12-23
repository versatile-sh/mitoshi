import { Panel } from '../../extensions/ExtensionPanels'
import { useExtensionParts } from '../../extensions/parts'
import { useOneRepo, type PanelProps } from './parts'

/** A panel that an extension adds, in its place on a board. */
export const ExtensionPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const found = useExtensionParts().panels.find((p) => p.id === panel)
  return found ? <Panel panel={found} ask={repo ? { repo } : {}} /> : null
}
