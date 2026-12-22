import { href } from '../../app/route'
import { useExternalStore } from '../../lib/externalStore'
import { runName } from '../../lib/runName'
import { Button, RouteLink, StatusIcon, statusLook } from '../../ui'
import { endLine, placeLine } from './derive'
import { dismissNotice, noticeStore, type Notice } from './notices'
import { useFollowWatch } from './useFollows'
import './follow.css'

const NoticeCard = ({ notice: { key, follow, leaving } }: { notice: Notice }) => {
  const close = (): void => dismissNotice(key)
  return (
    <li className="notice" data-leaving={leaving || undefined}>
      <StatusIcon status="completed" conclusion={follow.conclusion} size={18} />
      <div className="notice-text">
        <RouteLink
          to={href({ name: 'run', repo: follow.repo, id: follow.id, attempt: 0 })}
          onNavigate={close}
        >
          {runName({ ...follow, number: follow.number || undefined })}
        </RouteLink>
        <span className={`notice-end tone-${statusLook('completed', follow.conclusion).tone}`}>
          {endLine(follow)}
        </span>
        <span className="notice-place">{placeLine(follow)}</span>
      </div>
      <Button variant="ghost" icon="x" aria-label="Close" onClick={close} />
    </li>
  )
}

/** Watches the followed runs and says at the corner of the page when one of them ended. */
export const FollowLayer = () => {
  useFollowWatch()
  const notices = useExternalStore(noticeStore)
  return (
    <div role="status" aria-label="Followed runs that ended">
      {notices.length > 0 ? (
        <ul className="notices">
          {notices.map((n) => (
            <NoticeCard key={n.key} notice={n} />
          ))}
        </ul>
      ) : null}
    </div>
  )
}
