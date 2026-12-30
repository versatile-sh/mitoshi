import { isRouteErrorResponse, Links, Meta, Outlet, Scripts, ScrollRestoration, useLocation, useMatches } from 'react-router';
import { RootProvider } from 'fumadocs-ui/provider/react-router';
import type { Route } from './+types/root';
import './app.css';
import kitSheet from '@/kit/styles/index.css?url';
import skin from '@/kit/matter/skin.webp?url';
import codeFont from '@/kit/fonts/jetbrains-mono.woff2?url';
import strongFont from '@/kit/fonts/noto-sans-600.woff2?url';
import textFont from '@/kit/fonts/noto-sans-400.woff2?url';
import titleFont from '@/kit/fonts/space-grotesk.woff2?url';
import { PrefetchLink } from '@/components/prefetch-link';
import { SkipLink } from '@/components/skip-link';
import { RouteLink } from '@/components/kit-route';
import { LinkProvider, themeScript } from '@/kit';
import SearchDialog from '@/components/search-lazy';
import { layoutWords, TextContext, textOf, type Messages } from '@/lib/text';
import { languageOf } from '../src/languages';
import NotFound from './routes/not-found';

export const links: Route.LinksFunction = () => [
  { rel: 'stylesheet', href: kitSheet },
  { rel: 'icon', href: '/favicon.svg', type: 'image/svg+xml' },
  { rel: 'icon', href: '/favicon.ico', sizes: '16x16 32x32 48x48' },
  { rel: 'icon', href: '/favicon-16.png', type: 'image/png', sizes: '16x16' },
  { rel: 'icon', href: '/favicon-32.png', type: 'image/png', sizes: '32x32' },
  { rel: 'icon', href: '/favicon-48.png', type: 'image/png', sizes: '48x48' },
  { rel: 'icon', href: '/favicon-192.png', type: 'image/png', sizes: '192x192' },
  { rel: 'icon', href: '/favicon-512.png', type: 'image/png', sizes: '512x512' },
  { rel: 'apple-touch-icon', href: '/apple-touch-icon.png', sizes: '180x180' },
  { rel: 'alternate', type: 'text/plain', title: 'llms.txt', href: '/llms.txt' },
  { rel: 'alternate', type: 'application/rss+xml', title: 'Mitoshi blog (RSS)', href: '/blog/rss.xml' },
  { rel: 'alternate', type: 'application/atom+xml', title: 'Mitoshi blog', href: '/blog/feed.xml' },
  { rel: 'preload', href: skin, as: 'image', type: 'image/webp', fetchPriority: 'high' },
  ...[titleFont, textFont, strongFont, codeFont].map((href) => ({ rel: 'preload', href, as: 'font', type: 'font/woff2', crossOrigin: 'anonymous' as const })),
];

const docsComponents = { Link: PrefetchLink };
const docsSearch = { SearchDialog };
const docsTheme = { enabled: false };
const layoutLanguages = new Map<string, { locale: string; translations: Record<string, string> }>();

function layoutLanguage(locale: string, text: Messages) {
  const known = layoutLanguages.get(locale) ?? { locale, translations: layoutWords(text) };
  layoutLanguages.set(locale, known);
  return known;
}

export function Layout({ children }: { children: React.ReactNode }) {
  const { tag } = languageOf(useLocation().pathname);
  const text = textOf(useMatches());
  return (
    <html lang={tag} data-product="mitoshi" suppressHydrationWarning>
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta name="theme-color" content="#f8f8f9" suppressHydrationWarning />
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
        <Meta />
        <Links />
      </head>
      <body>
        <TextContext value={text}>
          <SkipLink />
          <LinkProvider link={RouteLink}>
            <RootProvider components={docsComponents} search={docsSearch} theme={docsTheme} i18n={layoutLanguage(tag, text)}>
              {children}
            </RootProvider>
          </LinkProvider>
        </TextContext>
        <ScrollRestoration />
        <Scripts />
      </body>
    </html>
  );
}

export default function App() {
  return <Outlet />;
}

export function ErrorBoundary({ error }: Route.ErrorBoundaryProps) {
  if (isRouteErrorResponse(error) && error.status === 404) return <NotFound />;
  return <NotFound broken={import.meta.env.DEV && error instanceof Error ? error.message : true} />;
}
