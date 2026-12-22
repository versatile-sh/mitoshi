import { Inline } from '@/components/ui';
import { faq } from '@/lib/copy';

/** The questions as independent disclosures: native details elements, each linkable by its id, none closing another. */
export function Faq() {
  return (
    <section id="faq" className="faq" aria-labelledby="faq-title">
      <h2 id="faq-title">{faq.title}</h2>
      <div>
        {faq.items.map((item) => (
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
