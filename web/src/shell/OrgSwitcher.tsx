import { useMemo } from 'react'
import { useAllRepos, useActiveOrg, useOrgs, useSwitchOrg } from '../features/workspace/org'
import { LOCAL_ORG, inOrg, orgLabel, sameOrg } from '../lib/workspace'
import { Avatar, Icon, Picker, type PickerOption } from '../ui'

const markOf = (org: string) => <Avatar name={org} github={!sameOrg(org, LOCAL_ORG)} size="md" />

/** A list to change the organization the portal works in; with a single one there is nothing to change and nothing is shown. */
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
        mark: markOf(o),
        hint: String(inOrg(all, o).length),
      })),
    [orgs, all],
  )
  if (org === '' || orgs.length < 2) return null
  return (
    <Picker
      label={`Organization: ${orgLabel(org)}`}
      title={orgLabel(org)}
      triggerClassName="org-btn"
      options={options}
      value={org}
      onSelect={switchOrg}
      placement={expanded ? 'start' : 'right'}
      trigger={
        <>
          {markOf(org)}
          <span className="org-name">{orgLabel(org)}</span>
          <Icon name="selector" size={14} />
        </>
      }
    />
  )
}
