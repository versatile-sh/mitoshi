import { createFromSource } from 'fumadocs-core/search/server';
import { sourceIn } from '@/lib/source';
import { languages, searchFile } from '../../src/languages';
import type { Route } from './+types/search';

/** The search index of the docs in the language of its address. */
export async function loader({ request }: Route.LoaderArgs) {
  const { pathname } = new URL(request.url);
  const language = languages.find((one) => searchFile(one) === pathname) ?? languages[0];
  return createFromSource(sourceIn(language), language.prefix ? {} : { language: 'english' }).staticGET();
}
