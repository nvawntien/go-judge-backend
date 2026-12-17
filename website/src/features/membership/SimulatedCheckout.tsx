import type { Receipt } from './api';
import styles from './Membership.module.css';

const cards = [
  { holder: 'Demo Learner', number: '0000 0000 0000 0001', expires: '12/39', code: '000' },
  { holder: 'Sample Learner', number: '0000 0000 0000 0002', expires: '06/40', code: '001' },
];

export function SimulatedCheckout({
  cardIndex,
  onSelect,
}: {
  cardIndex: number;
  onSelect: (i: number) => void;
}) {
  const card = cards[cardIndex];
  return (
    <fieldset className={styles.fieldset}>
      <legend>Simulated payment</legend>
      <label className={styles.fieldRow}>
        Plan{' '}
        <select aria-label="Plan" className="ac-select" style={{ padding: '0 10px' }}>
          <option>Premium · 30 days · No charge</option>
        </select>
      </label>
      <label className={styles.fieldRow}>
        Test card{' '}
        <select
          className="ac-select"
          style={{ padding: '0 10px' }}
          value={cardIndex}
          onChange={(e) => onSelect(Number(e.target.value))}
        >
          {cards.map((c, i) => (
            <option key={c.number} value={i}>
              Demo card {i + 1}
            </option>
          ))}
        </select>
      </label>
      <p className={styles.checkoutCopy}>
        Choose a synthetic card. These demo details stay in your browser.
      </p>
      <div className={styles.cardPreview}>
        <div className={styles.cardField}>
          Cardholder name <output>{card.holder}</output>
        </div>
        <div className={styles.cardField}>
          Card number <output className="ac-tabular">{card.number}</output>
        </div>
        <div className={styles.cardField}>
          Expiration date <output className="ac-tabular">{card.expires}</output>
        </div>
        <div className={styles.cardField}>
          CVV <output className="ac-tabular">{card.code}</output>
        </div>
      </div>
    </fieldset>
  );
}

export function ReceiptHistory({ receipts }: { receipts: Receipt[] }) {
  return (
    <section aria-label="Transaction history" className={styles.receiptSection}>
      <h2>Transaction history</h2>
      <p className={styles.receiptHint}>
        {receipts.length
          ? 'Latest 50 simulated checkouts. See current membership above for access.'
          : 'No simulated checkouts yet.'}
      </p>
      {receipts.map((r) => (
        <details key={r.id} className={styles.receiptItem}>
          <summary className="ac-tabular">
            Premium receipt · {new Date(r.created_at).toLocaleString()} · {r.id.slice(0, 8)}
          </summary>
          <div className={styles.receiptDetails}>
            <p>Simulated payment completed · No charge</p>
            <p style={{ fontFamily: 'var(--font-mono)' }}>Receipt {r.id}</p>
            <p>
              30 days added. Expiry at checkout{' '}
              <time dateTime={r.premium_until}>{new Date(r.premium_until).toLocaleString()}</time>
            </p>
          </div>
        </details>
      ))}
    </section>
  );
}
