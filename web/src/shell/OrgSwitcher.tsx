import { useMemo } from 'react'
import { useAllRepos, useActiveOrg, useOrgs, useSwitchOrg } from '../features/workspace/org'
import { LOCAL_ORG, inOrg, orgLabel, sameOrg } from '../lib/workspace'
import { Avatar, Picker, type PickerOption } from '../ui'

const markOf = (org: string, size: 'sm' | 'md') => (
  <Avatar name={org} github={!sameOrg(org, LOCAL_ORG)} size={size} />
)

/** The organization the portal is working in; with more than one to see, a list to change it. */
export const OrgSwitcher = () => {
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
      <span className="rail-org" role="img" aria-label={`Organization ${orgLabel(org)}`}>
        {markOf(org, 'md')}
      </span>
    )
  return (
    <Picker
      label="Switch organization"
      tip={`Organization: ${orgLabel(org)}`}
      tipPlacement="right"
      triggerClassName="rail-org"
      options={options}
      value={org}
      onSelect={switchOrg}
      placement="right"
      caret={false}
      trigger={markOf(org, 'md')}
    />
  )
}
