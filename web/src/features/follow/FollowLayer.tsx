import { href } from '../../app/route'
import { useExternalStore } from '../../lib/externalStore'
import { runName } from '../../lib/runName'
import { Button, RouteLink, StatusIcon, Toast, statusLook } from '../../ui'
import { endLine, placeLine } from './derive'
import { dismissNotice, noticeStore, type Notice } from './notices'
import { useFollowWatch } from './useFollows'
import './follow.css'

const NoticeCard = ({ notice: { key, follow, leaving } }: { notice: Notice }) => {
  const close = (): void => dismissNotice(key)
  return (
    <Toast
      icon={<StatusIcon status="completed" conclusion={follow.conclusion} size={18} />}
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
      <strong className={`tone-${statusLook('completed', follow.conclusion).tone}`}>{endLine(follow)}</strong>
      <span className="toast-note">{placeLine(follow)}</span>
    </Toast>
  )
}

/** Watches the followed runs and says at the corner of the page when one of them ended. */
export const FollowLayer = () => {
  useFollowWatch()
  const notices = useExternalStore(noticeStore)
  return notices.map((n) => <NoticeCard key={n.key} notice={n} />)
}
