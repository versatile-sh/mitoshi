import { href } from '../../app/route'
import { useExternalStore } from '../../lib/externalStore'
import { runName } from '../../lib/runName'
import { Button, Icon, RouteLink, StatusIcon, Toast, statusLook } from '../../ui'
import { endLine, placeLine } from './derive'
import { dismissNotice, noticeStore, type Notice, type Refusal } from './notices'
import type { Follow } from './types'
import { useFollowWatch } from './useFollows'
import './follow.css'

const Sign = ({ follow, refusal }: { follow: Follow; refusal: Refusal | undefined }) =>
  refusal ? (
    <span className="status-icon tone-warn" aria-hidden>
      <Icon name="alert" size={18} />
    </span>
  ) : (
    <StatusIcon status="completed" conclusion={follow.conclusion} size={18} />
  )

const NoticeCard = ({ notice: { key, follow, leaving, refusal } }: { notice: Notice }) => {
  const close = (): void => dismissNotice(key)
  const tone = refusal ? 'warn' : statusLook('completed', follow.conclusion).tone
  return (
    <Toast
      icon={<Sign follow={follow} refusal={refusal} />}
      actions={<Button variant="ghost" icon="x" aria-label="Close" onClick={close} />}
      {...(leaving ? { leaving } : {})}
    >
      <RouteLink
        className="toast-title"
        to={href({ name: 'run', repo: follow.repo, id: follow.id, attempt: 0 })}
        onNavigate={close}
      >
        {runName({ ...follow, number: follow.number || undefined })}
      </RouteLink>
      <strong className={`tone-${tone}`}>{refusal?.what ?? endLine(follow)}</strong>
      <span className="toast-note">{refusal?.why ?? placeLine(follow)}</span>
    </Toast>
  )
}

/** Watches the followed runs and says at the corner of the page when one of them ended. */
export const FollowLayer = () => {
  useFollowWatch()
  const notices = useExternalStore(noticeStore)
  return notices.map((n) => <NoticeCard key={n.key} notice={n} />)
}
