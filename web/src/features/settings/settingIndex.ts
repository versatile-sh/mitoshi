import type { SettingsTab } from '../../app/route'
import { href } from '../../app/route'
import { shownThresholds, type SettingsDoc } from './model'
import { maySeeTab, settingsTabInfo, settingsTabInfos, type SettingsReader } from './tabs'

/** One thing a person can look for in Settings; without an `id` it is the section itself. `words` are what else people call it, `about` says what it is for. */
export type SettingEntry = { tab: SettingsTab; id?: string; label: string; words: string; about?: string }

type Known = readonly [id: string, label: string, words: string]

/** The settings with a fixed place, each under the `id` of its row; a test keeps the list and the rows in step. */
export const knownSettings: Partial<Record<SettingsTab, readonly Known[]>> = {
  general: [
    ['follow', 'Follow a repository', 'add subscribe owner repo new'],
    ['repos', 'Followed repositories', 'unfollow stop remove list found discovered token'],
  ],
  display: [
    ['theme', 'Theme', 'dark light mode colour color appearance black white system'],
    ['density', 'Density', 'compact comfortable spacing row height'],
    ['requests', 'GitHub requests in the menu', 'rate limit budget hourly quota'],
    ['timezone', 'Time zone', 'clock utc local hour date'],
    ['numbers', 'Numbers', 'decimal separator thousands locale language'],
    ['durations', 'Durations', 'minutes seconds format clock'],
    ['range', 'Time range on opening', 'default period last hours days'],
    ['refresh', 'Refresh on opening', 'default auto reload interval'],
    ['reset', 'Reset the display', 'default start over'],
  ],
  data: [
    ['fast', 'Check while a run is going', 'polling fast interval seconds refresh github'],
    ['slow', 'Check while nothing runs', 'polling slow idle interval seconds refresh github'],
    ['history', 'Earlier runs to compare with', 'history depth baseline runs'],
    ['store', 'Store', 'database disk memory file path data'],
    ['retention', 'How long things are kept', 'retention days runs samples logs audit delete'],
    ['caches', 'Caches of the server', 'clear cache memory entries lifetime stale'],
    ['browser-cache', 'Cache of this browser', 'clear reload stale old data'],
    ['file', 'Configuration file', 'yaml mitoshi.yaml reload error restart path'],
    ['features', 'Features', 'flags on off prs logs diagnosis graph'],
    ['panels', 'Panels of the home page', 'dashboard widgets'],
    ['session', 'This server', 'version mode user sampler'],
    ['sign-in', 'Sign-in', 'login log in password account link browser 30 days local user'],
  ],
  cost: [
    [
      'prices',
      'Price of a minute',
      'runner machine rate dollars usd multiplier linux windows macos cost billing',
    ],
    ['self-hosted', 'Price of a self-hosted minute', 'own runner rate dollars usd'],
    ['price-source', 'GitHub list prices', 'source date versions history reset default'],
  ],
  detectors: [['reset-detectors', 'Reset every detector', 'default start over all numbers']],
  tokens: [
    ['github-token', 'GitHub token', 'pat scopes rate limit requests left app'],
    ['ingest-token', 'Sampler token', 'ingest rotate file mcp sampler secret'],
    ['api-tokens', 'API tokens', 'personal access service account create revoke script'],
  ],
  orgs: [['orgs', 'Organizations to follow', 'owners github organisation filter']],
  integrations: [
    ['mcp', 'Connect an AI client', 'mcp server claude cursor code copilot agent setup command'],
    ['mcp-address', 'Address of the MCP server', 'mcp http url endpoint token client'],
    ['clients', 'AI clients that asked', 'mcp sessions connected'],
    ['tools', 'What an AI client may ask', 'mcp tools functions agent read only'],
    ['github', 'GitHub App', 'installation id team server'],
    ['events', 'Events from GitHub', 'webhook delivery secret push live'],
    [
      'sinks',
      'Destinations of alerts',
      'sink slack teams discord pagerduty opsgenie email webhook notification channel',
    ],
    ['sources', 'How each repository is read', 'webhook polling source delivery requests last hour'],
  ],
  extensions: [
    ['extensions', 'Installed extensions', 'plugin program panel channel link switch on off'],
    ['folder', 'Folder of the extensions', 'directory path read again reload'],
    ['programs', 'Extensions that run a program', 'allow executable security'],
    ['pinned', 'Which extensions are read', 'digest pin allow list security'],
    ['write-extension', 'Write an extension', 'template new example own create'],
  ],
  access: [
    ['people', 'People who are signed in', 'users sessions sign out revoke member'],
    ['links', 'Linked GitHub accounts', 'link release free company identity sso account taken'],
    ['bindings', 'Who may read what', 'role binding team group permission grant'],
    ['new-line', 'Give a role to more people', 'add binding team group email domain'],
    ['check', 'Check a person', 'resolve permission test why role'],
    ['service-accounts', 'Service accounts', 'robot bot machine script new create'],
    ['all-tokens', 'Tokens of everyone', 'api token revoke owner'],
    ['providers', 'Ways to sign in', 'sso oidc saml okta google github provider login'],
    ['erase', 'Erase a person, a repository or an organization', 'gdpr delete personal data forget'],
  ],
  policy: [
    ['dry-run', 'Ask the policy', 'dry run test simulate allow deny try'],
    ['rules', 'Rules of the policy', 'policy as code allow deny access'],
    ['roles', 'Roles', 'admin auditor viewer grants actions'],
  ],
  audit: [
    ['events', 'Events', 'who read signed in changed audit filter'],
    ['chain', 'Proof that the log was not changed', 'chain verify hash tamper export download csv ndjson'],
  ],
  compliance: [
    ['build', 'This build', 'version commit go release'],
    ['provenance', 'Provenance', 'slsa signature attestation verify'],
    ['sbom', 'List of parts', 'sbom bill of materials spdx cyclonedx packages licence license'],
    ['dependencies', 'Libraries', 'dependencies licence license policy modules'],
  ],
  ai: [
    ['ai-allow', 'Allow the assistant', 'ask chat enable on off'],
    ['ai-model', 'Model', 'provider llm claude gpt'],
    ['ai-data', 'What the assistant may see', 'data classes logs code privacy external'],
    ['ai-budget', 'Budget of each person', 'usd limit per day user cost'],
    ['ai-budget-org', 'Budget of the organization', 'usd limit per day cost'],
    ['ai-keep', 'How long conversations are kept', 'retention days delete'],
    ['ai-audit', 'What the audit log keeps', 'digest redacted text'],
  ],
}

const detectorEntries = (doc: SettingsDoc): SettingEntry[] =>
  doc.detectors.flatMap((d) => [
    {
      tab: 'detectors' as const,
      id: d.id,
      label: d.name,
      words: `${d.id} ${d.category}`,
      about: d.summary,
    },
    ...shownThresholds(d).map((t) => ({
      tab: 'detectors' as const,
      id: `${d.id}.${t.key}`,
      label: `${d.name}: ${t.label.toLowerCase()}`,
      words: `${d.id} ${t.key} threshold`,
      about: t.help,
    })),
  ])

/** Everything this person can find in Settings: the sections, the settings in them, and every detector with its numbers. */
export const settingEntries = (who: SettingsReader, doc: SettingsDoc | null | undefined): SettingEntry[] => {
  const open = settingsTabInfos.filter((t) => maySeeTab(t, who))
  return [
    ...open.map((t) => ({ tab: t.value, label: t.label, words: '', about: t.lead })),
    ...open.flatMap((t) =>
      (knownSettings[t.value] ?? []).map(([id, label, words]) => ({ tab: t.value, id, label, words })),
    ),
    ...(doc ? detectorEntries(doc) : []),
  ]
}

/** The address that opens the section of a setting and shows its row. */
export const settingHref = ({ tab, id }: Pick<SettingEntry, 'tab' | 'id'>): string =>
  href({ name: 'settings', tab, ...(id ? { query: `at=${encodeURIComponent(id)}` } : {}) })

/** The name of the section that holds a setting, as the search shows it. */
export const placeOf = (entry: SettingEntry): string =>
  entry.id ? settingsTabInfo(entry.tab).label : settingsTabInfo(entry.tab).lead
