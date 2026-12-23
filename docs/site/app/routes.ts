import { index, route, type RouteConfig } from '@react-router/dev/routes';
import { languages, searchFile, type Language } from '../src/languages';

const pagesIn = ({ id }: Language) => [
  index('routes/home.tsx', { id: `home-${id}` }),
  route('docs/*', 'routes/docs.tsx', { id: `docs-${id}` }),
  route('blog', 'routes/blog.tsx', { id: `blog-${id}` }),
  route('blog/:slug', 'routes/blog-post.tsx', { id: `blog-post-${id}` }),
  route('*', 'routes/not-found.tsx', { id: `not-found-${id}` }),
];

export default languages.flatMap((language) => [
  route(searchFile(language).slice(1), 'routes/search.ts', { id: `search-${language.id}` }),
  ...(language.prefix ? [route(language.prefix.slice(1), `routes/${language.id}.ts`, pagesIn(language))] : pagesIn(language)),
]) satisfies RouteConfig;
