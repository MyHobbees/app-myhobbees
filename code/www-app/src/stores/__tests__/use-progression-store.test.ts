import { progressApi, type CompleteStepResult, type Progress } from '@/lib/progress-api';
import { boxRating, useProgressionStore } from '@/stores/use-progression-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/progress-api', () => ({
  progressApi: { me: jest.fn(), completeStep: jest.fn(), rateBox: jest.fn() },
}));

const api = progressApi as unknown as { me: jest.Mock; completeStep: jest.Mock; rateBox: jest.Mock };

const progress: Progress = {
  points: 120,
  level: 1,
  xpIntoLevel: 120,
  nextLevelAt: 500,
  xpToNextLevel: 380,
  streak: 2,
  weeklyActivity: [],
  badges: [],
};

const result = (over: Partial<CompleteStepResult> = {}): CompleteStepResult => ({
  justCompleted: false,
  tutorialCompleted: false,
  boxCompleted: false,
  xpGained: 0,
  newBadges: [],
  ...over,
});

beforeEach(() => {
  jest.resetAllMocks();
  api.me.mockResolvedValue(progress);
  useProgressionStore.setState({ progress: null, stepsDone: {}, lastTutorialId: null, celebration: null, ratings: {} });
});

describe('useProgressionStore', () => {
  it('holds no progress before the API answers', () => {
    expect(useProgressionStore.getState().progress).toBeNull();
    expect(useProgressionStore.getState().stepsDone).toEqual({});
  });

  it('refreshes the home data after validating a step', async () => {
    api.completeStep.mockResolvedValue(result());
    await useProgressionStore.getState().completeStep('t1', 's1');
    expect(api.completeStep).toHaveBeenCalledWith('t1', 's1');
    expect(useProgressionStore.getState().progress).toEqual(progress);
    expect(useProgressionStore.getState().stepsDone.t1).toEqual(['s1']);
    expect(useProgressionStore.getState().lastTutorialId).toBe('t1');
  });

  it('celebrates a completed tutorial once', async () => {
    const badge = { id: 'premiere-creation', title: 'Première création', description: 'd' };
    api.completeStep.mockResolvedValue(
      result({ justCompleted: true, tutorialCompleted: true, xpGained: 50, newBadges: [badge] }),
    );
    await useProgressionStore.getState().completeStep('t1', 's1');
    expect(useProgressionStore.getState().celebration?.xpGained).toBe(50);
    expect(useProgressionStore.getState().celebration?.newBadges).toEqual([badge]);
    useProgressionStore.getState().dismissCelebration();
    expect(useProgressionStore.getState().celebration).toBeNull();
  });

  it('does not celebrate a replayed step', async () => {
    api.completeStep.mockResolvedValue(result({ tutorialCompleted: true }));
    await useProgressionStore.getState().completeStep('t1', 's1');
    expect(useProgressionStore.getState().celebration).toBeNull();
  });

  it('does not call the API twice for an already validated step', async () => {
    api.completeStep.mockResolvedValue(result());
    await useProgressionStore.getState().completeStep('t1', 's1');
    expect(await useProgressionStore.getState().completeStep('t1', 's1')).toBeNull();
    expect(api.completeStep).toHaveBeenCalledTimes(1);
  });

  it('reverts the step when the API fails', async () => {
    api.completeStep.mockRejectedValue(new Error('boom'));
    await expect(useProgressionStore.getState().completeStep('t1', 's1')).rejects.toThrow('boom');
    expect(useProgressionStore.getState().stepsDone.t1).toEqual([]);
  });

  it('stores the rating once the API accepted it', async () => {
    api.rateBox.mockResolvedValue({ stars: 4, comment: 'Top', newBadges: [] });
    await useProgressionStore.getState().rateBox('7', 4, 'Top');
    expect(api.rateBox).toHaveBeenCalledWith('7', 4, 'Top');
    expect(useProgressionStore.getState().ratings['7']).toEqual({ stars: 4, comment: 'Top' });
  });

  it('keeps the box unrated when the API refuses the rating', async () => {
    api.rateBox.mockRejectedValue(new Error('403'));
    await expect(useProgressionStore.getState().rateBox('7', 4, '')).rejects.toThrow('403');
    expect(useProgressionStore.getState().ratings['7']).toBeUndefined();
  });

  it('falls back to the rating returned by the catalogue', () => {
    expect(boxRating(undefined, { myRating: { stars: 3, comment: null } })).toEqual({ stars: 3, comment: '' });
    expect(boxRating(undefined, { myRating: null })).toBeUndefined();
    expect(boxRating({ stars: 5, comment: 'x' }, { myRating: null })).toEqual({ stars: 5, comment: 'x' });
  });
});
