import { isSettingsSection, type SettingsTab } from '../../app/route'
import type { IconName, TabSection } from '../../ui'

export type SettingsTabInfo = {
  value: SettingsTab
  label: string
  /** One line that says what the section is for; the head of the section and the search both show it. */
  lead: string
  icon: IconName
  admin?: boolean
  local?: boolean
}

const groups: { label: string; tabs: SettingsTabInfo[] }[] = [
  {
    label: 'General',
    tabs: [
      {
        value: 'general',
        label: 'Repositories',
        lead: 'The repositories this server reads from GitHub.',
        icon: 'repo',
      },
      {
        value: 'display',
        label: 'Display',
        lead: 'How Mitoshi looks in this browser. A change applies at once and stays in this browser.',
        icon: 'sun',
      },
      {
        value: 'data',
        label: 'Server',
        lead: 'How this server reads GitHub, what it keeps and what its configuration file says.',
        icon: 'disk',
      },
    ],
  },
  {
    label: 'Detection',
    tabs: [
      {
        value: 'detectors',
        label: 'Detectors',
        lead: 'What Mitoshi looks for in every run, and the numbers from which it speaks up.',
        icon: 'flag',
      },
      {
        value: 'cost',
        label: 'CI prices',
        lead: 'What one minute of each runner costs. Every cost in Mitoshi comes from this table.',
        icon: 'dollar',
        admin: true,
        local: true,
      },
    ],
  },
  {
    label: 'Connections',
    tabs: [
      {
        value: 'tokens',
        label: 'Tokens',
        lead: 'The tokens this server uses and gives out. A value is never shown again.',
        icon: 'key',
      },
      {
        value: 'orgs',
        label: 'Organizations',
        lead: 'The GitHub organizations this server shows and reads.',
        icon: 'org',
        admin: true,
        local: true,
      },
      {
        value: 'integrations',
        label: 'Integrations',
        lead: 'What is connected to Mitoshi: AI clients, GitHub events and places that receive alerts.',
        icon: 'link',
      },
      {
        value: 'extensions',
        label: 'Extensions',
        lead: 'What was added to this server: a rule, a channel, a panel or a link, each from a folder of its own.',
        icon: 'command',
        admin: true,
        local: true,
      },
    ],
  },
  {
    label: 'Security',
    tabs: [
      {
        value: 'access',
        label: 'Access',
        lead: 'Who may sign in and which repositories each person reads.',
        icon: 'user',
        admin: true,
      },
      {
        value: 'policy',
        label: 'Policy',
        lead: 'The access rules this server applies, and a test of them on any person.',
        icon: 'code',
        admin: true,
      },
      {
        value: 'audit',
        label: 'Audit log',
        lead: 'Who signed in, what they read and what they changed.',
        icon: 'shield',
        admin: true,
      },
      {
        value: 'compliance',
        label: 'Compliance',
        lead: 'What this build of Mitoshi is made of and how to check it.',
        icon: 'book',
        admin: true,
      },
    ],
  },
]

const assistant: SettingsTabInfo = {
  value: 'ai',
  label: 'Assistant',
  lead: 'Whether this organization may ask the assistant, with which model and what it may see.',
  icon: 'spark',
}

/** Every section of Settings in the order of the page. */
export const settingsTabInfos: readonly SettingsTabInfo[] = [...groups.flatMap((g) => g.tabs), assistant]

/** The sections that were pages of their own, as the path line and the command palette read them. */
export const settingsSectionInfos: readonly (SettingsTabInfo & { description: string })[] = settingsTabInfos
  .filter((t) => isSettingsSection(t.value))
  .map(({ value, label, lead, icon, admin = false }) => ({
    value,
    label,
    lead,
    icon,
    admin,
    description: lead,
  }))

/** The name, the line and the icon of one section. */
export const settingsTabInfo = (tab: SettingsTab): SettingsTabInfo =>
  settingsTabInfos.find((t) => t.value === tab) ?? assistant

export type SettingsReader = { isAdmin: boolean; adminAi: boolean; isLocal: boolean }

/** True when this person may use the section: an administrator page asks for an administrator, or for the person who runs a local server when it is marked local. */
export const maySeeTab = (tab: SettingsTabInfo, who: SettingsReader): boolean =>
  tab.value === 'ai' ? who.adminAi : !tab.admin || who.isAdmin || (tab.local === true && who.isLocal)

/** The tabs of Settings with the sections each one holds: the ones this person may use, and always the one that is open. */
export const settingsSectionsFor = (who: SettingsReader, open: SettingsTab): TabSection<SettingsTab>[] => [
  ...groups.flatMap(({ label, tabs }) => {
    const views = tabs.filter((t) => maySeeTab(t, who) || t.value === open)
    const first = views[0]
    return first ? [{ value: first.value, label, views }] : []
  }),
  ...(who.adminAi || open === 'ai' ? [{ value: 'ai' as const, label: assistant.label }] : []),
]
