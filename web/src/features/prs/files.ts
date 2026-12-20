import type { Tone } from '../../ui'
import type { FileStatus, PrFile } from './types'

/** A file with more changed lines than this, or a patch longer than `LONG_PATCH`, starts collapsed. */
export const LONG_CHANGES = 400

export const LONG_PATCH = 40_000

export const startsCollapsed = (f: PrFile): boolean =>
  f.patch === undefined || f.changes > LONG_CHANGES || f.patch.length > LONG_PATCH

export const statusTone: Record<FileStatus, Tone> = {
  added: 'ok',
  removed: 'danger',
  modified: 'neutral',
  renamed: 'info',
  copied: 'info',
  changed: 'neutral',
  unchanged: 'neutral',
}

export const filesTotals = (files: PrFile[]): { additions: number; deletions: number } => ({
  additions: files.reduce((n, f) => n + f.additions, 0),
  deletions: files.reduce((n, f) => n + f.deletions, 0),
})

/** What a file shows instead of a diff, or null when it has patch text to show. */
export type NoDiff = 'binary' | 'oversized' | 'cut' | 'renamed'

export const noDiff = (f: PrFile): NoDiff | null => {
  if (f.patch !== undefined && f.patch !== '') return null
  if (f.patch_truncated) return 'cut'
  if (f.additions + f.deletions > 0) return 'oversized'
  return f.status === 'renamed' || f.status === 'copied' ? 'renamed' : 'binary'
}

export const noDiffText: Record<NoDiff, string> = {
  binary: 'Binary file, or no text to compare.',
  oversized: 'GitHub does not send the diff of a file this large.',
  cut: 'The pull request has more diff than Mitoshi shows; this file is past the limit.',
  renamed: 'Renamed without changes to its content.',
}

/** The pull request's files page on the provider, for what Mitoshi does not show. */
export const filesUrl = (prUrl: string): string => `${prUrl}/files`

/** The names a file shows: its path, and the path it had before a rename. */
export const fileTitle = (f: PrFile): { name: string; from: string | null } => ({
  name: f.filename,
  from: f.previous_filename && f.previous_filename !== f.filename ? f.previous_filename : null,
})
