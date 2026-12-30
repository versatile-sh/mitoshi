import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { documents, originalOf } from './translations';

const datesFile = join(import.meta.dir, '../content-dates.json');
const isDate = (value: string) => /^\d{4}-\d{2}-\d{2}$/.test(value);

function git(repo: string, args: string[]): string | undefined {
  try {
    const run = Bun.spawnSync(['git', ...args], { cwd: repo, stdout: 'pipe', stderr: 'ignore' });
    return run.exitCode === 0 ? run.stdout.toString().trim() : undefined;
  } catch {
    return undefined;
  }
}

function today(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
}

function lineDate(repo: string, path: string, slug: string): string | undefined {
  const line = git(repo, ['blame', '-w', '--date=short', '-L', `/slug: '${slug}'/,+1`, '--', path]);
  if (/^0+\s/.test(line ?? '')) return today();
  return /\s(\d{4}-\d{2}-\d{2})\s+\d+\)/.exec(line ?? '')?.[1];
}

/** The author date (YYYY-MM-DD) of the last commit that touched a path, or its line of one page after a `#`. Today when that is not committed, undefined when git or the history is unavailable. */
export function gitDate(repo: string, source: string): string | undefined {
  const [path, slug] = source.split('#') as [string, string?];
  if (slug) return lineDate(repo, path, slug);
  if (git(repo, ['status', '--porcelain', '--', path])) return today();
  const date = git(repo, ['log', '-1', '--format=%as', '--', path]);
  return date !== undefined && isDate(date) ? date : undefined;
}

/** True when git can report the full history of the repository. */
export function hasHistory(repo: string): boolean {
  return git(repo, ['rev-parse', '--is-shallow-repository']) === 'false';
}

/** The committed dates, keyed by source path. */
export function committedDates(): Record<string, string> {
  if (!existsSync(datesFile)) return {};
  const parsed: unknown = JSON.parse(readFileSync(datesFile, 'utf8'));
  if (typeof parsed !== 'object' || parsed === null) return {};
  return Object.fromEntries(Object.entries(parsed).filter((pair): pair is [string, string] => typeof pair[1] === 'string' && isDate(pair[1])));
}

/** The last modification date of a docs source: from git when it has the full history, else from the committed dates file. */
export function lastModified(repo: string, path: string): string | undefined {
  return (hasHistory(repo) ? gitDate(repo, path) : undefined) ?? committedDates()[path];
}

/** The day on which the English document changed, when that is later than the last change of its translation. */
export function newerOriginal(dateOf: (source: string) => string | undefined, source: string): string | undefined {
  const [original, own] = [dateOf(originalOf(source)), dateOf(source)];
  return original && own && original > own ? original : undefined;
}

export { datesFile };
