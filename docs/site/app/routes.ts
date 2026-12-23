import { index, route, type RouteConfig } from '@react-router/dev/routes';
import { languages } from '../src/languages';

export default [
  index('routes/home.tsx'),
  route('docs/*', 'routes/docs.tsx'),
  route('blog', 'routes/blog.tsx'),
  route('blog/:slug', 'routes/blog-post.tsx'),
  route('api/search', 'routes/search.ts'),
  ...languages
    .filter(({ prefix }) => prefix)
    .map(({ id, prefix }) => route(prefix.slice(1), `routes/${id}.ts`, [index('routes/home.tsx', { id: `home-${id}` }), route('*', 'routes/not-found.tsx', { id: `not-found-${id}` })])),
  route('*', 'routes/not-found.tsx'),
] satisfies RouteConfig;
