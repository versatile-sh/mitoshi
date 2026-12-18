import { Inline, SectionHead } from '@/components/ui';
import { faq } from '@/lib/copy';

/** Eight questions as independent disclosures: native details elements, each linkable by its id, none closing another. */
export function Faq() {
  return (
    <section id="faq" className="section section-wash" aria-labelledby="faq-title">
      <div className="frame">
        <SectionHead id="faq-title" title={faq.title} lead={faq.lead} />
        <div className="faq">
          {faq.items.map((item) => (
            <details key={item.id} id={`faq-${item.id}`} className="faq-item">
              <summary>
                <span>{item.q}</span>
                <span className="faq-icon" aria-hidden="true" />
              </summary>
              <p>
                <Inline text={item.a} />
              </p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
