import type { SettingsSection, SettingsTab } from '../../app/route'
import type { IconName, TabSection } from '../../ui'

export type SettingsTabInfo = { value: SettingsTab; label: string; admin?: boolean }

export type SettingsSectionInfo = {
  value: SettingsSection
  label: string
  description: string
  icon: IconName
  admin?: boolean
}

export const settingsSectionInfos: SettingsSectionInfo[] = [
  {
    value: 'integrations',
    label: 'Integrations',
    description: 'MCP server and its connected clients, GitHub App and webhook, notification sinks.',
    icon: 'code',
  },
  {
    value: 'access',
    label: 'Access',
    description: 'Roles and policy: who may read which repository.',
    icon: 'key',
    admin: true,
  },
  {
    value: 'audit',
    label: 'Audit log',
    description: 'Who read what and who signed in, in team mode.',
    icon: 'shield',
    admin: true,
  },
  {
    value: 'policy',
    label: 'Policy',
    description: 'The access rules as code, with a dry run for any subject, action and repository.',
    icon: 'code',
    admin: true,
  },
  {
    value: 'compliance',
    label: 'Compliance',
    description: 'Build version, provenance, SBOM and dependency policy of this server.',
    icon: 'book',
    admin: true,
  },
]

const groups: { label: string; tabs: SettingsTabInfo[] }[] = [
  {
    label: 'General',
    tabs: [
      { value: 'general', label: 'Repositories' },
      { value: 'display', label: 'Display' },
      { value: 'data', label: 'Data' },
    ],
  },
  {
    label: 'Detection',
    tabs: [
      { value: 'detectors', label: 'Detectors' },
      { value: 'cost', label: 'CI prices', admin: true },
    ],
  },
  {
    label: 'Connections',
    tabs: [
      { value: 'tokens', label: 'Tokens' },
      { value: 'orgs', label: 'Organizations', admin: true },
      { value: 'integrations', label: 'Integrations' },
    ],
  },
  {
    label: 'Security',
    tabs: [
      { value: 'access', label: 'Access', admin: true },
      { value: 'policy', label: 'Policy', admin: true },
      { value: 'audit', label: 'Audit log', admin: true },
      { value: 'compliance', label: 'Compliance', admin: true },
    ],
  },
]

/** The tabs of Settings with the pages each one holds: the administrator pages only for administrators, and always the page that is open. */
export const settingsSectionsFor = (
  isAdmin: boolean,
  adminAi: boolean,
  open: SettingsTab,
): TabSection<SettingsTab>[] => [
  ...groups.flatMap(({ label, tabs }) => {
    const views = tabs.filter((t) => !t.admin || isAdmin || t.value === open)
    const first = views[0]
    return first ? [{ value: first.value, label, views }] : []
  }),
  ...(adminAi ? [{ value: 'ai' as const, label: 'Assistant' }] : []),
]
