import type { ReactNode } from 'react'
import type { SettingsTab } from '../../app/route'
import { ErrorState, Empty, Skeleton } from '../../ui'
import { Sheet } from './Sheet'

type NoticeProps = {
  tab: SettingsTab
  loading?: boolean
  error?: unknown
  onRetry?: () => void
  /** Why the section has nothing to show, and what would fill it. */
  title?: string
  why?: ReactNode
}

/** A section that has no settings to show yet: it is loading, it failed, or it says why this person or this server has none. */
export const Notice = ({ tab, loading, error, onRetry, title = '', why = '' }: NoticeProps) => (
  <Sheet tab={tab}>
    <div className="st-blank">
      {loading ? (
        <Skeleton lines={6} />
      ) : error ? (
        <ErrorState error={error} {...(onRetry ? { onRetry } : {})} />
      ) : (
        <Empty title={title}>{why}</Empty>
      )}
    </div>
  </Sheet>
)
