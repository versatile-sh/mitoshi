import type { RowAllow } from './rowLinks.ts'

export const rowAllowlist: RowAllow[] = [
  {
    file: 'src/features/failures/FailuresTab.tsx',
    match: 'failures-cause',
    reason:
      'A failure cause lists up to four runs, so the row has no single destination to stretch a link to.',
  },
  {
    file: 'src/features/onboarding/StepBodies.tsx',
    match: 'key={r}',
    reason:
      'An inline list of repository chips: each item is exactly as wide as its link, so no click zone is lost.',
  },
  {
    file: 'src/features/run/JobDetail.tsx',
    match: 'key={s.number}',
    reason:
      'The link is the whole step line: it wraps the status, name and duration, so the row is the link.',
  },
]
