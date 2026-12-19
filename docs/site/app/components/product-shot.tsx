import { useSyncExternalStore } from 'react';
import { useTheme } from 'next-themes';
import { shotFiles, shotPath, shotSrcSet, shotWidths, type ShotId } from '@/lib/shot-files';
import { shotCopy } from '@/lib/shots';

type ImageProps = { id: ShotId; sizes: string; priority?: boolean };

const subscribe = () => () => undefined;
const useHydrated = () => useSyncExternalStore(subscribe, () => true, () => false);

/** One capture as a picture: AVIF with a WebP fallback. Until hydration it follows the system colour scheme, so one image is fetched; after it, a chosen theme decides. */
export function ShotImage({ id, sizes, priority = false }: ImageProps) {
  const { resolvedTheme } = useTheme();
  const chosen = useHydrated() ? resolvedTheme : undefined;
  const dark = chosen === 'dark' ? 'all' : chosen === 'light' ? 'not all' : '(prefers-color-scheme: dark)';
  const file = shotFiles[id];
  const widths = shotWidths(id);
  return (
    <picture>
      <source type="image/avif" media={dark} srcSet={shotSrcSet(id, 'dark', 'avif')} sizes={sizes} />
      <source type="image/webp" media={dark} srcSet={shotSrcSet(id, 'dark', 'webp')} sizes={sizes} />
      <source type="image/avif" srcSet={shotSrcSet(id, 'light', 'avif')} sizes={sizes} />
      <img
        src={shotPath(id, 'light', widths[1]!, 'webp')}
        srcSet={shotSrcSet(id, 'light', 'webp')}
        sizes={sizes}
        width={file.width}
        height={file.height}
        alt={shotCopy[id].alt}
        loading={priority ? 'eager' : 'lazy'}
        fetchPriority={priority ? 'high' : 'low'}
        decoding="async"
      />
    </picture>
  );
}

type ShotProps = ImageProps & { caption?: boolean; className?: string; idle?: boolean };

/** A real capture of the portal in a frame with its title and the Demo data label. An idle shot keeps the frame and its box and loads nothing. */
export function ProductShot({ id, sizes, priority, caption = true, className = '', idle = false }: ShotProps) {
  const file = shotFiles[id];
  const copy = shotCopy[id];
  return (
    <figure className={`shot ${className}`}>
      <div className="screen shot-frame">
        <div className="screen-bar">
          <span className="screen-title">{copy.title}</span>
          <span className="sample-tag">Demo data</span>
        </div>
        <div className="shot-image" style={{ '--ratio': `${file.width} / ${file.height}` } as React.CSSProperties}>
          {idle ? null : <ShotImage id={id} sizes={sizes} priority={priority} />}
        </div>
      </div>
      {caption ? <figcaption className="shot-caption">{copy.caption}</figcaption> : null}
    </figure>
  );
}
