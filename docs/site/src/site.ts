import { member } from './family';

export const siteUrl = member('mitoshi').url;
export const repoUrl = 'https://github.com/versatile-sh/mitoshi';
export const repoBlob = `${repoUrl}/blob/main/`;
export const rawUrl = 'https://raw.githubusercontent.com/versatile-sh/mitoshi/main/';
export const installCommand = `curl -fsSL ${siteUrl}/install | sh`;
export const skillPath = 'skills/mitoshi-setup/SKILL.md';
export const skillUrl = `${rawUrl}${skillPath}`;
export const skillInstallCommand = `mkdir -p ~/.claude/skills/mitoshi-setup && curl -fsSL ${skillUrl} -o ~/.claude/skills/mitoshi-setup/SKILL.md`;
export const released = false;
export const org = { url: member('versatile').url, github: 'https://github.com/versatile-sh' };

/** The whole address of a path of the site as a search engine knows it: only the root ends in a slash. */
export const addressOf = (path: string): string => new URL(path, siteUrl).href;
