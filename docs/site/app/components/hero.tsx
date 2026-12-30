import { Look } from '@/components/look';
import { useLinkTo } from '@/components/site-link';
import { Button, Command, FirstWords, Lines } from '@/kit';
import { family, installCommand } from '@/lib/shared';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

/** The two ways in: the quick start, and the guide to run it for a team. */
export function StartLinks() {
  const text = useText().hero;
  const linkTo = useLinkTo();
  return (
    <>
      <Button main size="large" href={linkTo(docRoutes.quickStart)}>
        {text.start}
      </Button>
      <Button size="large" href={linkTo(docRoutes.deploy)}>
        {text.deploy}
      </Button>
    </>
  );
}

/** What Mitoshi is good for, the ways in, and one run told with clay right below. */
export function Hero() {
  const { hero: text, page } = useText();
  const { title, underlined } = text;
  return (
    <section className="hero k-wide" aria-labelledby="hero-title">
      <FirstWords>{family}</FirstWords>
      <h1 id="hero-title" className="k-hero-title">
        <Lines of={[title.slice(0, -underlined.length).trim(), underlined]} stroke />
      </h1>
      <p className="k-lead">{text.lead}</p>
      <div className="start-links">
        <StartLinks />
        <Command text={installCommand} copy={text.copy} copied={page.copied} />
      </div>
      <Look />
    </section>
  );
}
