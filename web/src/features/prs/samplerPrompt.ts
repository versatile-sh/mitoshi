import { ACTION_REF } from '../onboarding/snippets'
import { SAMPLER_DOCS } from '../run/RunStats'

/** The prompt that asks an AI agent to add the runner resources sampler to the workflows of `repo`, naming the measurements that are missing. */
export const samplerPrompt = (repo: string, missing: readonly string[]): string =>
  [
    `Add the Mitoshi runner resources sampler to the GitHub Actions workflows of the repository ${repo}, so its pull requests report ${missing.length > 0 ? missing.join(', ') : 'CPU, memory and disk usage'}.`,
    '',
    'In each job whose resource usage should be measured, add the first block as the first step and the second block as the last step, and change nothing else:',
    '',
    `- uses: ${ACTION_REF}`,
    '  with:',
    '    setup-go: "true"',
    '',
    `- uses: ${ACTION_REF}`,
    '  if: always()',
    '  with:',
    '    command: stop',
    '',
    'Rules: never print a token or write one to a file, never change a workflow trigger, and never push to the default branch. Make the change on a branch and open a pull request, and tell me to pin the action to a commit SHA before merging.',
    '',
    `Sampler guide: ${SAMPLER_DOCS}`,
  ].join('\n')
