import { useMemo } from 'react'
import { useAllRepos, useActiveOrg, useOrgs, useSwitchOrg } from '../features/workspace/org'
import { LOCAL_ORG, inOrg, orgLabel, sameOrg } from '../lib/workspace'
import { Avatar, Picker, type PickerOption } from '../ui'

const markOf = (org: string, size: 'sm' | 'md') => (
  <Avatar name={org} github={!sameOrg(org, LOCAL_ORG)} size={size} />
)

const Row = ({ org, expanded }: { org: string; expanded: boolean }) => (
  <>
    {markOf(org, 'md')}
    <span className="switcher-name" aria-hidden={!expanded}>
      {orgLabel(org)}
    </span>
  </>
)

/** The organization the portal is working in, at the top of the sidebar; with more than one to see, a list to change it. */
export const OrgSwitcher = ({ expanded }: { expanded: boolean }) => {
  const orgs = useOrgs()
  const org = useActiveOrg()
  const all = useAllRepos()
  const switchOrg = useSwitchOrg()
  const options = useMemo<PickerOption[]>(
    () =>
      orgs.map((o) => ({
        value: o,
        text: orgLabel(o),
        mark: markOf(o, 'sm'),
        hint: String(inOrg(all, o).length),
      })),
    [orgs, all],
  )
  if (org === '') return null
  if (orgs.length < 2)
    return (
      <div
        className="popover-trigger switcher-btn org-static"
        role="img"
        aria-label={`Organization ${orgLabel(org)}`}
      >
        <Row org={org} expanded={expanded} />
      </div>
    )
  return (
    <Picker
      label="Switch organization"
      triggerClassName="switcher-btn org-btn"
      options={options}
      value={org}
      onSelect={switchOrg}
      placement={expanded ? 'start' : 'right'}
      trigger={<Row org={org} expanded={expanded} />}
    />
  )
}
