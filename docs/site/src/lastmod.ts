/** The date (YYYY-MM-DD) of the last commit that touched a file of the repository, or undefined when git or the history is unavailable. */
export function lastModified(repo: string, path: string): string | undefined {
  try {
    const run = Bun.spawnSync(['git', 'log', '-1', '--format=%cs', '--', path], { cwd: repo, stdout: 'pipe', stderr: 'ignore' });
    if (run.exitCode !== 0) return undefined;
    const date = run.stdout.toString().trim();
    return /^\d{4}-\d{2}-\d{2}$/.test(date) ? date : undefined;
  } catch {
    return undefined;
  }
}
