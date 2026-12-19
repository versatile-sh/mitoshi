import { useMemo } from 'react'
import { useAllRepos, useActiveOrg, useOrgs, useSwitchOrg } from '../features/workspace/org'
import { LOCAL_ORG, inOrg, orgLabel, sameOrg } from '../lib/workspace'
import { Avatar, Picker, type PickerOption } from '../ui'

const markOf = (org: string, size: 'md') => (
  <Avatar name={org} github={!sameOrg(org, LOCAL_ORG)} size={size} />
)

/** The organization the portal is working in, a compact mark beside Settings in the tools row; with more than one to see, a list to change it. */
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
        mark: markOf(o, 'md'),
        hint: String(inOrg(all, o).length),
      })),
    [orgs, all],
  )
  if (org === '') return null
  if (orgs.length < 2)
    return (
      <div
        className="popover-trigger org-btn org-static"
        role="img"
        aria-label={`Organization: ${orgLabel(org)}`}
        title={orgLabel(org)}
      >
        {markOf(org, 'md')}
      </div>
    )
  return (
    <Picker
      label={`Organization: ${orgLabel(org)}`}
      title={orgLabel(org)}
      triggerClassName="org-btn"
      options={options}
      value={org}
      onSelect={switchOrg}
      placement={expanded ? 'top-end' : 'right-end'}
      trigger={markOf(org, 'md')}
    />
  )
}
