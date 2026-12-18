import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { Logo } from '@/components/logo';
import { ThemeToggle } from '@/components/theme-toggle';

/** The shared options of the home and docs layouts: the brand, no built-in links and the site's own theme switch. */
export function baseOptions(): BaseLayoutProps {
  return {
    nav: { title: <Logo />, url: '/' },
    links: [],
    themeSwitch: { component: <ThemeToggle /> },
  };
}
