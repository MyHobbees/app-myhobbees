import { forumApi, type ForumComment, type Topic } from '@/lib/forum-api';
import { feedKey, useForumStore } from '@/stores/use-forum-store';

jest.mock('@/lib/forum-api', () => ({
  forumApi: {
    listTopics: jest.fn(),
    getTopic: jest.fn(),
    createTopic: jest.fn(),
    createComment: jest.fn(),
    setLike: jest.fn(),
    boxTags: jest.fn(),
  },
}));

const api = forumApi as jest.Mocked<typeof forumApi>;

const author = { id: 1, username: 'lea', displayName: 'Léa', avatarKey: null };

function topic(id: number, overrides: Partial<Topic> = {}): Topic {
  return {
    id,
    title: `t${id}`,
    body: 'b',
    status: 'visible',
    isPinned: false,
    isStaff: false,
    likesCount: 3,
    commentsCount: 0,
    likedByMe: false,
    createdAt: '2026-01-01T00:00:00Z',
    tag: null,
    author,
    images: [],
    ...overrides,
  };
}

function comment(id: number, overrides: Partial<ForumComment> = {}): ForumComment {
  return {
    id,
    parentId: null,
    author,
    body: 'c',
    imageKey: null,
    status: 'visible',
    likesCount: 1,
    likedByMe: false,
    createdAt: '2026-01-01T00:00:00Z',
    replies: [],
    ...overrides,
  };
}

const params = { sort: 'recent' as const, tag: null, mine: false };

beforeEach(() => {
  jest.resetAllMocks();
  useForumStore.setState({ topics: {}, comments: {}, feeds: {}, boxTags: [] });
});

describe('feeds', () => {
  it('appends the next page behind the cursor without duplicates', async () => {
    api.listTopics
      .mockResolvedValueOnce({ items: [topic(2), topic(1)], nextCursor: 'c1' })
      .mockResolvedValueOnce({ items: [topic(1), topic(0)], nextCursor: null });
    await useForumStore.getState().loadFeed(params);
    await useForumStore.getState().loadMore(params);
    expect(api.listTopics).toHaveBeenLastCalledWith({ ...params, cursor: 'c1' });
    expect(useForumStore.getState().feeds[feedKey(params)].ids).toEqual([2, 1, 0]);
    expect(useForumStore.getState().feeds[feedKey(params)].nextCursor).toBeNull();
  });

  it('keeps the error and stops retrying on its own', async () => {
    api.listTopics.mockRejectedValue(new Error('boom'));
    await useForumStore.getState().loadFeed(params);
    const feed = useForumStore.getState().feeds[feedKey(params)];
    expect(feed).toMatchObject({ loaded: true, loading: false, error: 'boom' });
  });

  it('resets the feeds after publishing so the new topic is fetched first', async () => {
    api.listTopics.mockResolvedValue({ items: [topic(1)], nextCursor: null });
    await useForumStore.getState().loadFeed(params);
    api.createTopic.mockResolvedValue(topic(9));
    await useForumStore.getState().createTopic({ title: 't', body: 'b', imageKeys: ['k1', 'k2'] });
    expect(api.createTopic).toHaveBeenCalledWith({ title: 't', body: 'b', imageKeys: ['k1', 'k2'] });
    expect(useForumStore.getState().feeds).toEqual({});
    expect(useForumStore.getState().topics[9]).toBeDefined();
  });
});

describe('likes', () => {
  beforeEach(() => {
    useForumStore.setState({
      topics: { 1: topic(1) },
      comments: { 1: [comment(10, { replies: [comment(11, { parentId: 10 })] })] },
    });
  });

  it('updates the counter immediately then settles on the server value', async () => {
    api.setLike.mockResolvedValue({ liked: true, likesCount: 4 });
    const pending = useForumStore.getState().toggleTopicLike(1);
    expect(useForumStore.getState().topics[1]).toMatchObject({ likedByMe: true, likesCount: 4 });
    await pending;
    expect(api.setLike).toHaveBeenCalledWith('topic', 1, true);
  });

  it('rolls the topic counter back when the call fails', async () => {
    api.setLike.mockRejectedValue(new Error('500'));
    const pending = useForumStore.getState().toggleTopicLike(1);
    expect(useForumStore.getState().topics[1].likesCount).toBe(4);
    await pending;
    expect(useForumStore.getState().topics[1]).toMatchObject({ likedByMe: false, likesCount: 3 });
  });

  it('rolls a nested reply like back when the call fails', async () => {
    api.setLike.mockRejectedValue(new Error('500'));
    await useForumStore.getState().toggleCommentLike(1, 11);
    const reply = useForumStore.getState().comments[1][0].replies[0];
    expect(reply).toMatchObject({ likedByMe: false, likesCount: 1 });
  });

  it('ignores a second tap while the first call is in flight', async () => {
    api.setLike.mockResolvedValue({ liked: true, likesCount: 4 });
    const first = useForumStore.getState().toggleTopicLike(1);
    await useForumStore.getState().toggleTopicLike(1);
    await first;
    expect(api.setLike).toHaveBeenCalledTimes(1);
  });
});

describe('comments', () => {
  beforeEach(() => {
    useForumStore.setState({ topics: { 1: topic(1) }, comments: { 1: [comment(10)] } });
  });

  it('nests a reply under its parent and bumps the count', async () => {
    api.createComment.mockResolvedValue(comment(12, { parentId: 10 }));
    await useForumStore.getState().addComment(1, { body: 'r', parentId: 10 });
    const tree = useForumStore.getState().comments[1];
    expect(tree).toHaveLength(1);
    expect(tree[0].replies.map((r) => r.id)).toEqual([12]);
    expect(useForumStore.getState().topics[1].commentsCount).toBe(1);
  });

  it('appends a top-level comment at the root', async () => {
    api.createComment.mockResolvedValue(comment(13));
    await useForumStore.getState().addComment(1, { body: 'c' });
    expect(useForumStore.getState().comments[1].map((c) => c.id)).toEqual([10, 13]);
  });
});
