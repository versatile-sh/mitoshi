import { useVariables } from '../../../app/variables'
import { Cell, ErrorState, Skeleton, Stat } from '../../../ui'
import { drawnAs, panelOf } from '../known'

export type PanelProps = { panel: string }

type Answer = { data?: unknown; isError: boolean }

/** Whether nothing came and nothing is there to show in the meantime. */
export const isUnread = ({ data, isError }: Answer): boolean => isError && data === undefined

/** The one repository that a panel can be asked for: the one it is held to, else the only one picked on the page. */
export const useOneRepo = (): string | undefined => {
  const { repo } = useVariables()
  return repo.length === 1 ? repo[0] : undefined
}

/** What stands in the place of a panel while its code or its answer is on its way. */
export const Waiting = ({ panel }: PanelProps) => {
  const info = panelOf(panel)
  if (!info) return null
  return info.shape === 'figure' ? (
    <Stat id={drawnAs(panel)} title={info.title} info={info.asks} value="–" sub="Loading…" />
  ) : (
    <Cell id={drawnAs(panel)} title={info.title} body={info.shape}>
      <Skeleton lines={5} />
    </Cell>
  )
}

/** A panel whose answer did not come, with the way to ask again. */
export const NotRead = ({
  panel,
  error,
  onRetry,
}: PanelProps & { error: unknown; onRetry: () => unknown }) => {
  const info = panelOf(panel)
  if (!info) return null
  return info.shape === 'figure' ? (
    <Stat id={drawnAs(panel)} title={info.title} info={info.asks} off="This figure could not be read." />
  ) : (
    <Cell id={drawnAs(panel)} title={info.title}>
      <ErrorState error={error} onRetry={() => void onRetry()} />
    </Cell>
  )
}
