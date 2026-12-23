import { useSyncExternalStore } from 'react';
import { Link } from 'react-router';
import { usePage } from '@/lib/page';
import { languageOf, languages, pathIn, wantedOf } from '../../src/languages';

const never = () => () => {};
const wanted = () => wantedOf(navigator.languages);
const unknown = () => undefined;

/** This page in the other languages, each one under its own name; the one the browser asks for is marked, and the reader stays at the same place. */
export function LanguageLinks({ className }: { className?: string }) {
  const page = usePage();
  const asked = useSyncExternalStore(never, wanted, unknown);
  return languages
    .filter((language) => language !== languageOf(page))
    .map((language) => (
      <Link key={language.id} className={className} to={pathIn(language, page)} lang={language.tag} hrefLang={language.tag} data-code={language.tag.slice(0, 2)} data-asked={language === asked || undefined} prefetch="intent" preventScrollReset>
        {language.name}
      </Link>
    ));
}
