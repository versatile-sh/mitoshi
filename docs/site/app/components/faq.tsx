import { Inline } from '@/components/ui';
import { Fold, Part } from '@/kit';
import { useText } from '@/lib/text';

/** The questions beside their title: native details, each linkable by its id, none closing another. */
export function Faq() {
  const text = useText().faq;
  return (
    <Part id="faq" className="k-wide faq" at="start" title={text.title}>
      <div>
        {text.items.map((item) => (
          <Fold key={item.id} id={`faq-${item.id}`} title={item.q}>
            <p>
              <Inline text={item.a} />
            </p>
          </Fold>
        ))}
      </div>
    </Part>
  );
}
