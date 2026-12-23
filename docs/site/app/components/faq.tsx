import { Inline } from '@/components/ui';
import { useText } from '@/lib/text';

/** The questions as independent disclosures: native details elements, each linkable by its id, none closing another. */
export function Faq() {
  const text = useText().faq;
  return (
    <section id="faq" className="faq" aria-labelledby="faq-title">
      <h2 id="faq-title">{text.title}</h2>
      <div>
        {text.items.map((item) => (
          <details key={item.id} id={`faq-${item.id}`}>
            <summary>{item.q}</summary>
            <p>
              <Inline text={item.a} />
            </p>
          </details>
        ))}
      </div>
    </section>
  );
}
