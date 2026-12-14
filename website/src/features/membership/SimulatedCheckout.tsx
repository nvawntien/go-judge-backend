import type { Receipt } from './api';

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
    <fieldset style={{ display: 'grid', gap: 12, minWidth: 0 }}>
      <legend>Simulated payment</legend>
      <label>
        Plan{' '}
        <select aria-label="Plan">
          <option>Premium · 30 days · No charge</option>
        </select>
      </label>
      <label>
        Test card{' '}
        <select value={cardIndex} onChange={(e) => onSelect(Number(e.target.value))}>
          {cards.map((c, i) => (
            <option key={c.number} value={i}>
              Demo card {i + 1}
            </option>
          ))}
        </select>
      </label>
      <p>Choose a synthetic card. These demo details stay in your browser.</p>
      <div>
        Cardholder name <output>{card.holder}</output>
      </div>
      <div>
        Card number <output>{card.number}</output>
      </div>
      <div>
        Expiration date <output>{card.expires}</output>
      </div>
      <div>
        CVV <output>{card.code}</output>
      </div>
    </fieldset>
  );
}

export function ReceiptHistory({ receipts }: { receipts: Receipt[] }) {
  return (
    <section aria-label="Transaction history">
      <h2>Transaction history</h2>
      <p>
        {receipts.length
          ? 'Latest 50 simulated checkouts. See current membership above for access.'
          : 'No simulated checkouts yet.'}
      </p>
      {receipts.map((r) => (
        <details key={r.id} style={{ overflowWrap: 'anywhere' }}>
          <summary>
            Premium receipt · {new Date(r.created_at).toLocaleString()} · {r.id.slice(0, 8)}
          </summary>
          <p>Simulated payment completed · No charge</p>
          <p>Receipt {r.id}</p>
          <p>
            30 days added. Expiry at checkout{' '}
            <time dateTime={r.premium_until}>{new Date(r.premium_until).toLocaleString()}</time>
          </p>
        </details>
      ))}
    </section>
  );
}
