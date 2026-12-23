import { newHref } from '../alerting/openAt'
import { usePrefs } from '../../lib/prefs'
import type { RunView } from '../../model/types'
import { Button, Icon, Popover, RouteLink, Switch } from '../../ui'
import { useFollowMutation, useFollowsQuery, useUnfollowMutation } from './api'
import { browserNotices, setBrowserNotices } from './browserNotice'
import { findFollow, followOf } from './derive'
import type { Follow, FollowSink } from './types'
import './follow.css'

type ChoicesProps = { follow: Follow; sinks: readonly FollowSink[]; onStop: () => void }

const Choices = ({ follow, sinks, onStop }: ChoicesProps) => {
  usePrefs()
  const [change] = useFollowMutation()
  const browser = browserNotices()
  const send = (name: string, on: boolean): void => {
    const others = follow.sinks.filter((s) => s !== name)
    void change({ ...follow, sinks: on ? [...others, name] : others })
  }
  return (
    <div className="follow-panel">
      <p>This page tells you when it ends.</p>
      <div className="follow-ways">
        {browser === 'missing' || browser === 'blocked' ? null : (
          <Switch
            label="Browser notification"
            checked={browser === 'on'}
            onChange={(on) => void setBrowserNotices(on)}
          />
        )}
        {sinks.map((s) => (
          <Switch
            key={s.name}
            label={s.name}
            checked={follow.sinks.includes(s.name)}
            onChange={(on) => send(s.name, on)}
          />
        ))}
      </div>
      {browser === 'blocked' ? <p>Your browser blocks the notifications of this page.</p> : null}
      {sinks.length === 0 ? (
        <RouteLink to={newHref('sinks')}>Connect Slack or another destination</RouteLink>
      ) : null}
      <Button onClick={onStop}>Stop following</Button>
    </div>
  )
}

/** Follows a run that goes on: one click is enough, and the same place then says how to be told and how to stop. */
export const FollowButton = ({ view }: { view: RunView }) => {
  const { data, isError } = useFollowsQuery()
  const [follow] = useFollowMutation()
  const [unfollow] = useUnfollowMutation()
  const { run } = view
  const followed = findFollow(data, run)
  if (isError || run.status === 'completed') return null
  if (!followed)
    return (
      <Button icon="bell" disabled={!data} onClick={() => void follow(followOf(view))}>
        <span className="follow-word">Follow</span>
      </Button>
    )
  return (
    <Popover
      label="Following this run"
      triggerName={null}
      placement="end"
      triggerClassName="is-quiet is-following"
      trigger={
        <>
          <Icon name="bell" />
          <span className="follow-word">Following</span>
        </>
      }
    >
      {(close) => (
        <Choices
          follow={followed}
          sinks={data?.sinks ?? []}
          onStop={() => {
            close()
            void unfollow({ repo: run.repo, id: run.id })
          }}
        />
      )}
    </Popover>
  )
}
