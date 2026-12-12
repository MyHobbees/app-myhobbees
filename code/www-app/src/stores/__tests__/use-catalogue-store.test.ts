import { ApiError } from '@/lib/api';
import { catalogueApi } from '@/lib/catalogue';
import { useAuthStore } from '@/stores/use-auth-store';
import { useCatalogueStore } from '@/stores/use-catalogue-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/catalogue', () => ({
  ...jest.requireActual('@/lib/catalogue'),
  catalogueApi: { catalogue: jest.fn() },
}));

const mocked = catalogueApi.catalogue as jest.Mock;
const user = { id: 1, email: 'a@b.fr', displayName: null, username: null, avatarKey: null };
const empty = { locked: false, themes: [], boxPlans: [], tutorials: [] };

beforeEach(() => {
  mocked.mockReset();
  useCatalogueStore.getState().reset();
  useAuthStore.setState({ token: null, user: null });
});

describe('catalogue store', () => {
  it('stores the catalogue once loaded', async () => {
    mocked.mockResolvedValue({ ...empty, locked: true });
    await useCatalogueStore.getState().load();
    expect(useCatalogueStore.getState().status).toBe('ready');
    expect(useCatalogueStore.getState().data?.locked).toBe(true);
  });

  it('exposes an error state that a retry can recover from', async () => {
    mocked.mockRejectedValueOnce(new ApiError(0, 'Connexion au serveur impossible'));
    await useCatalogueStore.getState().load();
    expect(useCatalogueStore.getState().status).toBe('error');
    expect(useCatalogueStore.getState().error).toBe('Connexion au serveur impossible');

    mocked.mockResolvedValueOnce(empty);
    await useCatalogueStore.getState().load();
    expect(useCatalogueStore.getState().status).toBe('ready');
  });

  it('clears the catalogue on logout', async () => {
    mocked.mockResolvedValue(empty);
    useAuthStore.setState({ token: 'tok', user });
    await useCatalogueStore.getState().load();
    useAuthStore.getState().logout();
    expect(useCatalogueStore.getState().data).toBeNull();
    expect(useCatalogueStore.getState().status).toBe('idle');
  });
});
