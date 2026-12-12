import { apiRequest } from '@/lib/api';

export type ShipmentBox = { name: string; theme: string; level: number };

export type Shipment = {
  id: string;
  box: ShipmentBox;
  status: 'preparing' | 'shipped';
  trackingCode: string | null;
  trackingUrl: string | null;
  shippedAt: string | null;
  createdAt: string;
};

export type NextShipment = {
  date: string;
  box: ShipmentBox | null;
  changeDeadline: string;
  canChange: boolean;
};

export type ShipmentsResponse = {
  nextShipment: NextShipment | null;
  shipments: Shipment[];
};

export const shipmentsApi = {
  get: () => apiRequest<ShipmentsResponse>('/v1/app/me/shipments'),
  setNextBoxLevel: (level: number) =>
    apiRequest<unknown>('/v1/app/me/subscription/next-box', { method: 'PUT', body: { level } }),
};

export function formatShipmentDate(iso: string): string {
  return new Date(iso).toLocaleDateString('fr-FR', { day: 'numeric', month: 'long', timeZone: 'Europe/Paris' });
}

export function shipmentStatusLabel(shipment: Shipment): string {
  if (shipment.status === 'shipped') {
    return shipment.shippedAt ? `Expédiée le ${formatShipmentDate(shipment.shippedAt)}` : 'Expédiée';
  }
  return 'En préparation';
}

export function isTrackable(shipment: Shipment): boolean {
  return shipment.status === 'shipped' && !!shipment.trackingUrl && /^https?:\/\//i.test(shipment.trackingUrl);
}
