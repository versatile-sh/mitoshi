import { StartLinks } from '@/components/hero';
import { useText } from '@/lib/text';

/** The end of the page: the two ways in once more. */
export function Close() {
  const { title, text } = useText().close;
  return (
    <section id="start" className="close" aria-labelledby="close-title">
      <h2 id="close-title">{title}</h2>
      <div>
        <p>{text}</p>
        <StartLinks />
      </div>
    </section>
  );
}
