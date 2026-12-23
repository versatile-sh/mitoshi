import type { ReactNode } from 'react'
import type { SettingsTab } from '../../app/route'
import { Button, ErrorState, Empty, Skeleton } from '../../ui'
import { openHelp } from '../help/helpStore'
import { Sheet } from './Sheet'

type NoticeProps = {
  tab: SettingsTab
  loading?: boolean
  error?: unknown
  onRetry?: () => void
  /** Why the section has nothing to show, and what would fill it. */
  title?: string
  why?: ReactNode
  /** The guide that says how to get it; it opens beside the page. */
  guide?: { label: string; slug: string; at?: string } | undefined
}

/** A section that has no settings to show yet: it is loading, it failed, or it says why this person or this server has none. */
export const Notice = ({ tab, loading, error, onRetry, title = '', why = '', guide }: NoticeProps) => (
  <Sheet tab={tab}>
    <div className="st-blank">
      {loading ? (
        <Skeleton lines={6} />
      ) : error ? (
        <ErrorState error={error} {...(onRetry ? { onRetry } : {})} />
      ) : (
        <>
          <Empty title={title}>{why}</Empty>
          {guide ? (
            <Button
              className="st-guide"
              onClick={() =>
                openHelp({ view: 'guide', guide: guide.slug, ...(guide.at ? { anchor: guide.at } : {}) })
              }
            >
              {guide.label}
            </Button>
          ) : null}
        </>
      )}
    </div>
  </Sheet>
)
