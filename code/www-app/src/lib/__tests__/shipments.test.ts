import { isTrackable, shipmentStatusLabel, type Shipment } from '@/lib/shipments';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));

const base: Shipment = {
  id: '1',
  box: { name: 'Box Crochet', theme: 'crochet', level: 1 },
  status: 'shipped',
  trackingCode: 'TRK1',
  trackingUrl: 'https://carrier.example/t/TRK1',
  shippedAt: '2026-03-10T10:00:00Z',
  createdAt: '2026-03-08T10:00:00Z',
};

describe('shipments helpers', () => {
  it('opens tracking only for a shipped order with an http(s) link', () => {
    expect(isTrackable(base)).toBe(true);
    expect(isTrackable({ ...base, status: 'preparing', shippedAt: null })).toBe(false);
    expect(isTrackable({ ...base, trackingUrl: null })).toBe(false);
    expect(isTrackable({ ...base, trackingUrl: 'javascript:alert(1)' })).toBe(false);
  });

  it('labels the status in French', () => {
    expect(shipmentStatusLabel({ ...base, status: 'preparing', shippedAt: null })).toBe('En préparation');
    expect(shipmentStatusLabel(base)).toBe('Expédiée le 10 mars');
    expect(shipmentStatusLabel({ ...base, shippedAt: null })).toBe('Expédiée');
  });
});
