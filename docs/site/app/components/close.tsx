import { StartLinks } from '@/components/hero';
import { Command, Part } from '@/kit';
import { installCommand, released } from '@/lib/shared';
import { useText } from '@/lib/text';

/** The end of the page: one sentence, the command with what it needs, and the two ways in once more. */
export function Close() {
  const { close, hero, page } = useText();
  return (
    <Part id="start" className="k-wide close" title={close.title}>
      <div>
        <Command text={installCommand} copy={hero.copy} copied={page.copied} />
        <p className="close-note">{released ? hero.platforms : `${hero.platforms} ${hero.builds}`}</p>
      </div>
      <div className="start-links">
        <StartLinks />
      </div>
    </Part>
  );
}
