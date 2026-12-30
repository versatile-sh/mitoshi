import { createContext, use } from 'react';
import { useLocation } from 'react-router';

/** The address that the header and the footer of a missing page belong to. */
export const PageContext = createContext<string | undefined>(undefined);

/** The address of the page on screen, without the slash it ends in while the site is built, or the home page of the language where a page is missing. */
export function usePage(): string {
  const { pathname } = useLocation();
  return use(PageContext) ?? (pathname.replace(/\/+$/, '') || '/');
}
