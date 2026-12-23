import { shotFiles, shotPath, shotSrcSet, webpWidth, type ShotId } from '@/lib/shot-files';

type Wide = Exclude<ShotId, `${string}-phone`>;

const phone = '(max-width: 47.99rem)';

/** One picture of the product in the theme of the page, with a picture of its own for a phone. */
export function Shot({ id, alt }: { id: Wide; alt: string }) {
  const small: ShotId = `${id}-phone`;
  const { width, height } = shotFiles[id].part;
  return (['dark', 'light'] as const).map((theme) => (
    <picture key={theme} className="shot" data-theme={theme}>
      <source media={phone} type="image/avif" srcSet={shotSrcSet(small, theme, 'avif')} sizes="100vw" width={shotFiles[small].part.width} height={shotFiles[small].part.height} />
      <source media={phone} srcSet={shotSrcSet(small, theme, 'webp')} width={shotFiles[small].part.width} height={shotFiles[small].part.height} />
      <source type="image/avif" srcSet={shotSrcSet(id, theme, 'avif')} sizes="min(91.2vw, 84rem)" />
      <img src={shotPath(id, theme, webpWidth(id), 'webp')} alt={alt} width={width} height={height} loading="lazy" decoding="async" />
    </picture>
  ));
}
