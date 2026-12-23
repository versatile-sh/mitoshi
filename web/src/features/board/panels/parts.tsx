import { useVariables } from '../../../app/variables'
import { Cell, ErrorState, Skeleton, Stat } from '../../../ui'
import { drawnAs, panelOf } from '../known'

export type PanelProps = { panel: string }

type Answer = { data?: unknown; isError: boolean }

/** Whether nothing came and nothing is there to show in the meantime. */
export const isUnread = ({ data, isError }: Answer): boolean => isError && data === undefined

const oneOf = (picked: readonly string[]): string | undefined => (picked.length === 1 ? picked[0] : undefined)

/** The one repository that a panel can be asked for: the one it is held to, else the only one picked on the page. */
export const useOneRepo = (): string | undefined => oneOf(useVariables().repo)

/** The one workflow that a panel can be asked for: the only one picked on the page. */
export const useOneWorkflow = (): string | undefined => oneOf(useVariables().workflow)

/** The one branch type that a panel can be asked for: the only one picked on the page. */
export const useOneRef = (): string | undefined => oneOf(useVariables().ref)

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
