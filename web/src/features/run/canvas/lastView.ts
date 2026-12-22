import { readStored, writeStored } from '../../../app/persist'
import { isPipelineView, type PipelineView } from '../tabs'

const KEY = 'mitoshi-pipeline-view'

/** How the reader last looked at the jobs of a run; the canvas until they choose. */
export const lastPipelineView = (): PipelineView => {
  const stored = readStored(KEY)
  return isPipelineView(stored) ? stored : 'canvas'
}

export const rememberPipelineView = (view: PipelineView): void => writeStored(KEY, view)
