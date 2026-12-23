import { isRouteErrorResponse, Links, Meta, Outlet, Scripts, ScrollRestoration, useLocation, useMatches } from 'react-router';
import { RootProvider } from 'fumadocs-ui/provider/react-router';
import type { Route } from './+types/root';
import './app.css';
import displayLatin from '@fontsource/space-grotesk/files/space-grotesk-latin-500-normal.woff2?url';
import bodyLatin from '@fontsource/noto-sans/files/noto-sans-latin-400-normal.woff2?url';
import bodyBoldLatin from '@fontsource/noto-sans/files/noto-sans-latin-600-normal.woff2?url';
import { PrefetchLink } from '@/components/prefetch-link';
import { SkipLink } from '@/components/skip-link';
import { InputModality } from '@/components/input-modality';
import SearchDialog from '@/components/search-lazy';
import { layoutWords, TextContext, textOf } from '@/lib/text';
import { languageOf } from '../src/languages';
import NotFound from './routes/not-found';

export const links: Route.LinksFunction = () => [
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
  ...[displayLatin, bodyLatin, bodyBoldLatin].map((href) => ({ rel: 'preload', href, as: 'font', type: 'font/woff2', crossOrigin: 'anonymous' as const })),
];

export function Layout({ children }: { children: React.ReactNode }) {
  const { tag } = languageOf(useLocation().pathname);
  const text = textOf(useMatches());
  return (
    <html lang={tag} suppressHydrationWarning>
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta name="theme-color" media="(prefers-color-scheme: dark)" content="#010101" />
        <meta name="theme-color" media="(prefers-color-scheme: light)" content="#ffffff" />
        <Meta />
        <Links />
      </head>
      <body className="flex flex-col min-h-screen">
        <TextContext value={text}>
          <SkipLink />
          <RootProvider components={{ Link: PrefetchLink }} search={{ SearchDialog }} theme={{ disableTransitionOnChange: false }} i18n={{ locale: tag, translations: layoutWords(text) }}>
            {children}
          </RootProvider>
        </TextContext>
        <ScrollRestoration />
        <Scripts />
      </body>
    </html>
  );
}

/** Holds the missing page that the server sent, until the router knows whether the docs or the blog have the address. */
export function HydrateFallback() {
  return <NotFound />;
}

export default function App() {
  return (
    <>
      <InputModality />
      <Outlet />
    </>
  );
}

export function ErrorBoundary({ error }: Route.ErrorBoundaryProps) {
  if (isRouteErrorResponse(error) && error.status === 404) return <NotFound />;
  return <NotFound broken={import.meta.env.DEV && error instanceof Error ? error.message : true} />;
}
