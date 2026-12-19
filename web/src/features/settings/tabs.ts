import type { SettingsSection, SettingsTab } from '../../app/route'
import type { IconName } from '../../ui'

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

const coreTabInfos: SettingsTabInfo[] = [
  { value: 'general', label: 'General' },
  { value: 'detectors', label: 'Detectors' },
  { value: 'display', label: 'Display' },
  { value: 'data', label: 'Data' },
  { value: 'tokens', label: 'Tokens & connection' },
  { value: 'orgs', label: 'Organizations', admin: true },
  { value: 'cost', label: 'CI prices', admin: true },
]

const sectionTabInfos = (p: SettingsSectionInfo): SettingsTabInfo =>
  p.admin ? { value: p.value, label: p.label, admin: true } : { value: p.value, label: p.label }

const settingsTabInfos: SettingsTabInfo[] = [...coreTabInfos, ...settingsSectionInfos.map(sectionTabInfos)]

/** The tabs a person sees: the administrator ones only for administrators, and always the tab that is open. */
export const visibleSettingsTabs = (
  isAdmin: boolean,
  adminAi: boolean,
  open: SettingsTab,
): SettingsTabInfo[] => [
  ...settingsTabInfos.filter((t) => !t.admin || isAdmin || t.value === open),
  ...(adminAi ? [{ value: 'ai' as const, label: 'Assistant', admin: true }] : []),
]
