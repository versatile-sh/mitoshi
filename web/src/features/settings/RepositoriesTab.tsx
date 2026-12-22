import { useState } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { toggleFavourite } from '../../app/workspaceSlice'
import { plural } from '../../lib/format'
import { Button, ClipLink, Input, SearchField } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { FOLLOW_COMMAND } from '../onboarding/snippets'
import { REPO_EXAMPLE, useFollow } from './FollowForm'
import type { SettingsDoc } from './model'
import { Setting } from './Setting'
import { Group, Sheet } from './Sheet'
import { useSave, type Saver } from './useSave'

const FIXED_LIST = 'The configuration file of this server sets the list.'
const SEARCH_FROM = 8

/** The repositories whose name holds every word of the search, by name. */
export const reposNamed = (repos: readonly string[], query: string): string[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return repos
    .filter((r) => words.every((w) => r.toLowerCase().includes(w)))
    .toSorted((a, b) => a.localeCompare(b))
}

type Gone = { repo: string; undo: () => void }

const FollowRow = ({
  saver,
  locked,
  gone,
  onFollow,
}: {
  saver: Saver
  locked: string
  gone: Gone | null
  onFollow: () => void
}) => {
  const { name, setName, submit, error } = useFollow(saver)
  const waiting = saver.saving && name !== ''
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        onFollow()
        submit()
      }}
    >
      <Setting
        id="follow"
        label="Follow a repository"
        help="The server first checks that its token can read it, then reads its latest runs."
        htmlFor="follow-name"
        aside={
          error ? (
            <span className="field-error" role="alert">
              {error}
            </span>
          ) : saver.problem ? (
            <span className="field-error" role="alert">
              {saver.problem.detail || saver.problem.title}
            </span>
          ) : gone ? (
            <>
              <span role="status">Stopped following {gone.repo}.</span>
              <Button variant="ghost" className="st-back" onClick={gone.undo}>
                Undo
              </Button>
            </>
          ) : null
        }
      >
        <span className="st-control st-follow">
          <Input
            mono
            id="follow-name"
            value={name}
            placeholder={REPO_EXAMPLE}
            disabled={locked !== '' || saver.saving}
            aria-invalid={error ? true : undefined}
            autoCapitalize="none"
            onChange={(e) => setName(e.target.value)}
          />
          <Button
            variant="primary"
            type="submit"
            disabled={locked !== '' || saver.saving || name.trim() === ''}
          >
            {waiting ? 'Checking' : 'Follow'}
          </Button>
        </span>
      </Setting>
    </form>
  )
}

const RepoRow = ({
  repo,
  favourite,
  locked,
  busy,
  onRemove,
}: {
  repo: string
  favourite: boolean
  locked: string
  busy: boolean
  onRemove: () => void
}) => {
  const dispatch = useAppDispatch()
  return (
    <li>
      <div className="st-row">
        <ClipLink className="mono st-repo goes" to={href({ name: 'repo', repo, tab: 'overview' })} tip={repo}>
          {repo}
        </ClipLink>
        <div className="st-control">
          <Button
            variant="ghost"
            icon="star"
            className={favourite ? 'is-starred' : ''}
            aria-pressed={favourite}
            aria-label={favourite ? `Remove ${repo} from favourites` : `Add ${repo} to favourites`}
            onClick={() => dispatch(toggleFavourite(repo))}
          >
            Favourite
          </Button>
          <Button
            variant="ghost"
            icon="x"
            aria-label={`Stop following ${repo}`}
            disabled={locked !== '' || busy}
            onClick={onRemove}
          >
            Unfollow
          </Button>
        </div>
      </div>
    </li>
  )
}

/** The repositories this server reads: one form to follow another, and the list with its own search. */
export const RepositoriesTab = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const favourites = useAppSelector((s) => s.workspace.prefs.favourites)
  const [query, setQuery] = useState('')
  const [gone, setGone] = useState<Gone | null>(null)
  const { repos, canFollow } = doc.general
  const locked = doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'
  const off = locked || (canFollow ? '' : FIXED_LIST)
  const starred = new Set(favourites.map((f) => f.toLowerCase()))
  const shown = reposNamed(repos, query)
  const follow = (repo: string) => {
    setGone(null)
    void saver.save({ general: { repos: { add: [repo] } } })
  }
  const remove = async (repo: string) => {
    setGone(null)
    if (await saver.save({ general: { repos: { remove: [repo] } } }))
      setGone({ repo, undo: () => follow(repo) })
  }
  return (
    <Sheet tab="general" locked={off}>
      <Group title="Follow">
        <FollowRow saver={saver} locked={off} gone={gone} onFollow={() => setGone(null)} />
      </Group>
      <Group
        id="repos"
        title="Followed"
        note={
          query.trim()
            ? `${shown.length} of ${plural(repos.length, 'repository', 'repositories')}`
            : plural(repos.length, 'repository', 'repositories')
        }
        {...(repos.length >= SEARCH_FROM
          ? {
              tools: (
                <SearchField
                  label="Search the followed repositories"
                  placeholder="Search by name"
                  value={query}
                  onChange={setQuery}
                />
              ),
            }
          : {})}
      >
        {repos.length === 0 ? (
          <div className="st-blank">
            <GuidedEmpty
              title="No repository is followed"
              why={off ? off : 'Follow one above, or start the server with a repository.'}
              action={{ kind: 'command', code: FOLLOW_COMMAND, label: 'serve command' }}
            />
          </div>
        ) : shown.length === 0 ? (
          <p className="st-row muted">No followed repository has that name.</p>
        ) : (
          <ul className="st-list" aria-label="Followed repositories">
            {shown.map((r) => (
              <RepoRow
                key={r}
                repo={r}
                favourite={starred.has(r.toLowerCase())}
                locked={off}
                busy={saver.saving}
                onRemove={() => void remove(r)}
              />
            ))}
          </ul>
        )}
      </Group>
    </Sheet>
  )
}
