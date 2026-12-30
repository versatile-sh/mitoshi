import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { Logo } from '@/components/logo';

/** What the docs layout needs from the site: its links, its theme and its languages live in the site header. */
export const docsOptions = () =>
  ({
    nav: { title: <Logo />, url: '/', mode: 'top' as const },
    links: [],
    themeSwitch: { enabled: false },
    searchToggle: { enabled: false },
    i18n: false,
  }) satisfies BaseLayoutProps & { nav: { mode: 'top' } };
