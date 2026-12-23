import { describe, expect, it } from 'bun:test';
import { themeScript } from './theme';

type Page = { stored?: string | null; systemIsDark: boolean; blocked?: boolean };

function open({ stored = null, systemIsDark, blocked = false }: Page) {
  const classes = new Set<string>();
  const heard: Record<string, () => void> = {};
  const system = { matches: systemIsDark, addEventListener: (_: string, follow: () => void) => (heard.system = follow) };
  const store = { theme: stored };
  const storage = {
    getItem: () => {
      if (blocked) throw new Error('storage is blocked');
      return store.theme;
    },
  };
  const root = { documentElement: { classList: { toggle: (name: string, on: boolean) => (on ? classes.add(name) : classes.delete(name)) } } };
  new Function('matchMedia', 'document', 'localStorage', 'addEventListener', themeScript)(
    () => system,
    root,
    storage,
    (name: string, follow: () => void) => (heard[name] = follow),
  );
  return { isDark: () => classes.has('dark'), system, store, heard };
}

describe('themeScript', () => {
  it('takes the theme of the system when the reader chose none', () => {
    expect(open({ systemIsDark: true }).isDark()).toBe(true);
    expect(open({ systemIsDark: false }).isDark()).toBe(false);
  });

  it('takes the theme the reader chose, whatever the system has', () => {
    expect(open({ stored: 'light', systemIsDark: true }).isDark()).toBe(false);
    expect(open({ stored: 'dark', systemIsDark: false }).isDark()).toBe(true);
  });

  it('follows the system while the reader chose none', () => {
    const page = open({ systemIsDark: false });
    page.system.matches = true;
    page.heard.system!();
    expect(page.isDark()).toBe(true);
  });

  it('follows a choice made in another tab', () => {
    const page = open({ systemIsDark: false });
    page.store.theme = 'dark';
    page.heard.storage!();
    expect(page.isDark()).toBe(true);
  });

  it('takes the theme of the system when the browser keeps nothing for a page', () => {
    expect(open({ systemIsDark: true, blocked: true }).isDark()).toBe(true);
  });
});
