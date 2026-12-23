import type { ExtensionInfo, ExtensionsDoc } from './types'

export const extension = (over: Partial<ExtensionInfo>): ExtensionInfo => ({
  name: 'x',
  state: 'ok',
  loaded_at: '2026-01-15T10:00:00Z',
  adds: [],
  programs: false,
  problems: [],
  did: { runs: 0, findings: 0, messages: 0, reports: 0, results: 0, errors: 0, ms: 0, recent: null },
  ...over,
})

export const extensionsDoc = (...extensions: ExtensionInfo[]): ExtensionsDoc => ({
  enabled: true,
  dir: '/etc/mitoshi/extensions',
  exists: true,
  secrets: 'MITOSHI_EXT_',
  programs: true,
  pinned_only: false,
  kept: true,
  looked_at: '2026-01-15T10:00:00Z',
  extensions,
  templates: [{ kind: 'link', program: false, files: [{ name: 'extension.yaml', text: 'name: mine' }] }],
})
