import { describe, expect, it } from 'vite-plus/test'
import { actionsText, actionText, reachText, roleMay, roleName, ruleText, sourceText } from './words'

describe('the words of Access', () => {
  it('names the line a role came from, and leaves another source as it is', () => {
    expect(sourceText('binding 4: group=testers')).toBe('the group testers')
    expect(sourceText('binding 3: email_domain=acme.com')).toBe('the email domain acme.com')
    expect(sourceText('binding 1: github_team=acme/platform')).toBe('the GitHub team acme/platform')
    expect(sourceText('policy group ops')).toBe('policy group ops')
    expect(sourceText('binding 1: constructor=x')).toBe('binding 1: constructor=x')
  })

  it('says how far a role reaches', () => {
    expect(reachText([])).toBe('every repository')
    expect(reachText(['acme/*'])).toBe('only acme/*')
    expect(reachText(['a/b', 'c/d'])).toBe('2 repositories')
    expect(reachText(['a/*', 'c-*'])).toBe('2 patterns')
    expect(reachText(['a/b', 'c/d', 'e/*'])).toBe('2 repositories and 1 pattern')
  })

  it.each([
    ['a rule of the file by its name', 'engineering', 'allowed by rule', 'Rule engineering'],
    ['its reason when that says more', 'infra', 'only platform', 'Rule infra: only platform'],
    [
      'a line of Access by its role',
      'binding-viewer',
      'allowed by rule',
      'Role Viewer, from a line of Access',
    ],
    ['that nothing fits', 'default-deny', 'no rule allows this', 'No rule allows this'],
    [
      'what GitHub answered for the person',
      'github-permission',
      'repository not readable with the user token',
      'GitHub does not let this person read it',
    ],
    [
      'what GitHub answered for the app',
      'github-permission',
      'repository not readable with the GitHub App',
      'The GitHub App of this server cannot read it',
    ],
    ['a name of the prototype as a rule', 'constructor', '', 'Rule constructor'],
  ])('says %s', (_, rule, reason, text) => {
    expect(ruleText(rule, reason)).toBe(text)
  })

  it('says several actions as one line of text', () => {
    expect(actionsText(['read_runs', 'read_samples', 'export'])).toBe(
      'Read runs, read CPU and memory samples, export',
    )
    expect(actionsText([])).toBe('')
  })

  it('shows a role or an action it does not know by its own name', () => {
    expect(roleName('owner')).toBe('owner')
    expect(roleMay('constructor')).toBe('')
    expect(actionText('read_runs')).toBe('Read runs')
    expect(actionText('toString')).toBe('toString')
  })
})
