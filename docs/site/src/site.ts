export const siteUrl = 'https://mitoshi.versatile.sh';
export const repoUrl = 'https://github.com/versatile-sh/mitoshi';
export const repoBlob = `${repoUrl}/blob/main/`;
export const rawUrl = 'https://raw.githubusercontent.com/versatile-sh/mitoshi/main/';
export const installCommand = 'curl -fsSL mitoshi.versatile.sh/install | sh';
export const skillPath = 'skills/mitoshi-setup/SKILL.md';
export const skillUrl = `${rawUrl}${skillPath}`;
export const skillInstallCommand = `mkdir -p ~/.claude/skills/mitoshi-setup && curl -fsSL ${skillUrl} -o ~/.claude/skills/mitoshi-setup/SKILL.md`;
export const released = false;
export const org = { name: 'Versatile', url: 'https://versatile.sh', github: 'https://github.com/versatile-sh', email: 'hello@versatile.sh' };
export const meta = {
  title: 'Mitoshi | Self-hosted CI observability for GitHub Actions',
  description: 'Follow GitHub Actions runs live, inspect CPU and memory by step, and trace failures to logs. Run Mitoshi locally or host it for your team. MIT licensed.',
  ogTitle: 'See what your pipeline is doing.',
  ogDescription: 'An open source dashboard for GitHub Actions, on your own machine or server. See where the time goes, what broke and what to change first.',
};
