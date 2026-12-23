import { useSyncExternalStore } from 'react';
import { Link, useLocation } from 'react-router';
import { inEveryLanguage, languageOf, languages, pathIn, wantedOf } from '../../src/languages';

const never = () => () => {};
const wanted = () => wantedOf(navigator.languages);
const unknown = () => undefined;

/** This page in the other languages, each one under its own name; the one the browser asks for is marked, and the reader stays at the same place. */
export function LanguageLinks({ className }: { className?: string }) {
  const { pathname } = useLocation();
  const asked = useSyncExternalStore(never, wanted, unknown);
  if (!inEveryLanguage(pathname)) return null;
  return languages
    .filter((language) => language !== languageOf(pathname))
    .map((language) => (
      <Link key={language.id} className={className} to={pathIn(language, pathname)} lang={language.tag} hrefLang={language.tag} data-asked={language === asked || undefined} prefetch="intent" preventScrollReset>
        {language.name}
      </Link>
    ));
}
