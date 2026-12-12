import { ApiError } from '@/lib/api';
import { shipmentsApi } from '@/lib/shipments';
import { useAuthStore } from '@/stores/use-auth-store';
import { useShipmentsStore } from '@/stores/use-shipments-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/shipments', () => ({
  ...jest.requireActual('@/lib/shipments'),
  shipmentsApi: { get: jest.fn() },
}));

const mocked = shipmentsApi.get as jest.Mock;
const user = { id: 1, email: 'a@b.fr', displayName: null, username: null, avatarKey: null };
const empty = { nextShipment: null, shipments: [] };

beforeEach(() => {
  mocked.mockReset();
  useShipmentsStore.getState().reset();
  useAuthStore.setState({ token: null, user: null });
});

describe('shipments store', () => {
  it('keeps no next shipment when the user has no active subscription', async () => {
    mocked.mockResolvedValue(empty);
    await useShipmentsStore.getState().load();
    expect(useShipmentsStore.getState().status).toBe('ready');
    expect(useShipmentsStore.getState().data?.nextShipment).toBeNull();
  });

  it('exposes an error a retry can recover from', async () => {
    mocked.mockRejectedValueOnce(new ApiError(0, 'Connexion au serveur impossible'));
    await useShipmentsStore.getState().load();
    expect(useShipmentsStore.getState().status).toBe('error');
    expect(useShipmentsStore.getState().error).toBe('Connexion au serveur impossible');

    mocked.mockResolvedValueOnce(empty);
    await useShipmentsStore.getState().load();
    expect(useShipmentsStore.getState().status).toBe('ready');
  });

  it('clears shipments on logout', async () => {
    mocked.mockResolvedValue(empty);
    useAuthStore.setState({ token: 'tok', user });
    await useShipmentsStore.getState().load();
    useAuthStore.getState().logout();
    expect(useShipmentsStore.getState().data).toBeNull();
    expect(useShipmentsStore.getState().status).toBe('idle');
  });
});
