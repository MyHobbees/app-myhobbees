import { ApiError } from '@/lib/api';
import { shipmentsApi } from '@/lib/shipments';
import { useAuthStore } from '@/stores/use-auth-store';
import { useShipmentsStore } from '@/stores/use-shipments-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/shipments', () => ({
  ...jest.requireActual('@/lib/shipments'),
  shipmentsApi: { get: jest.fn(), setNextBoxLevel: jest.fn() },
}));

const mocked = shipmentsApi.get as jest.Mock;
const mockedSet = shipmentsApi.setNextBoxLevel as jest.Mock;
const user = { id: 1, email: 'a@b.fr', displayName: null, username: null, avatarKey: null };
const empty = { nextShipment: null, shipments: [] };

beforeEach(() => {
  mocked.mockReset();
  mockedSet.mockReset();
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

  describe('changeNextBoxLevel', () => {
    const withBox = (level: number) => ({
      nextShipment: {
        date: '2026-07-20T00:00:00Z',
        box: { name: 'Box', theme: 'crochet', level },
        changeDeadline: '2026-07-13T00:00:00Z',
        canChange: true,
      },
      shipments: [],
    });

    it('saves the level then refreshes the store', async () => {
      mocked.mockResolvedValueOnce(withBox(1));
      await useShipmentsStore.getState().load();
      mockedSet.mockResolvedValue({});
      mocked.mockResolvedValueOnce(withBox(3));

      expect(await useShipmentsStore.getState().changeNextBoxLevel(3)).toBeNull();
      expect(mockedSet).toHaveBeenCalledWith(3);
      expect(useShipmentsStore.getState().data?.nextShipment?.box?.level).toBe(3);
    });

    it('keeps the previous choice and returns a message when the API refuses', async () => {
      mocked.mockResolvedValueOnce(withBox(1));
      await useShipmentsStore.getState().load();
      mockedSet.mockRejectedValue(new ApiError(502, 'Could not update subscription'));

      const message = await useShipmentsStore.getState().changeNextBoxLevel(3);
      expect(message).toContain('Réessayez');
      expect(useShipmentsStore.getState().data?.nextShipment?.box?.level).toBe(1);
    });

    it('refreshes after a 409 so a passed deadline locks the selector', async () => {
      mocked.mockResolvedValueOnce(withBox(1));
      await useShipmentsStore.getState().load();
      mockedSet.mockRejectedValue(new ApiError(409, 'Change deadline passed'));
      const locked = withBox(1);
      locked.nextShipment.canChange = false;
      mocked.mockResolvedValueOnce(locked);

      expect(await useShipmentsStore.getState().changeNextBoxLevel(3)).toContain('délai');
      expect(useShipmentsStore.getState().data?.nextShipment?.canChange).toBe(false);
    });

    it('refreshes after a 404 so an ended subscription hides the selector', async () => {
      mocked.mockResolvedValueOnce(withBox(1));
      await useShipmentsStore.getState().load();
      mockedSet.mockRejectedValue(new ApiError(404, 'No active subscription'));
      mocked.mockResolvedValueOnce(empty);

      expect(await useShipmentsStore.getState().changeNextBoxLevel(3)).toContain('Aucun abonnement');
      expect(useShipmentsStore.getState().data?.nextShipment).toBeNull();
    });

    it('does not refresh after a non-409 failure', async () => {
      mocked.mockResolvedValueOnce(withBox(1));
      await useShipmentsStore.getState().load();
      mockedSet.mockRejectedValue(new ApiError(502, 'x'));
      await useShipmentsStore.getState().changeNextBoxLevel(3);
      expect(mocked).toHaveBeenCalledTimes(1);
    });

    it('reports a refresh failure after a successful save', async () => {
      mockedSet.mockResolvedValue({});
      mocked.mockRejectedValueOnce(new ApiError(0, 'Connexion au serveur impossible'));
      expect(await useShipmentsStore.getState().changeNextBoxLevel(2)).toContain('Choix enregistré');
    });
  });
});
