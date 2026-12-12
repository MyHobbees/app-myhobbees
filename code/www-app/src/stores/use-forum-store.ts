import { create } from 'zustand';

import {
  forumApi,
  type BoxTag,
  type FeedSort,
  type ForumComment,
  type LikeTarget,
  type Topic,
} from '@/lib/forum-api';

export type FeedParams = { sort: FeedSort; tag: number | null; mine: boolean };

export type Feed = {
  ids: number[];
  nextCursor: string | null;
  loading: boolean;
  loaded: boolean;
  error: string | null;
};

export const emptyFeed: Feed = { ids: [], nextCursor: null, loading: false, loaded: false, error: null };

export function feedKey(params: FeedParams): string {
  return `${params.sort}|${params.tag ?? ''}|${params.mine ? 1 : 0}`;
}

type LikeState = { likedByMe: boolean; likesCount: number };

type ForumState = {
  topics: Record<number, Topic>;
  comments: Record<number, ForumComment[]>;
  feeds: Record<string, Feed>;
  boxTags: BoxTag[];
  loadBoxTags: () => Promise<void>;
  loadFeed: (params: FeedParams) => Promise<void>;
  loadMore: (params: FeedParams) => Promise<void>;
  loadTopic: (id: number) => Promise<void>;
  toggleTopicLike: (topicId: number) => Promise<void>;
  toggleCommentLike: (topicId: number, commentId: number) => Promise<void>;
  createTopic: (input: { title: string; body: string; imageKeys: string[]; boxPlanId?: number }) => Promise<Topic>;
  addComment: (
    topicId: number,
    input: { body: string; parentId?: number; imageKey?: string },
  ) => Promise<ForumComment>;
};

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : 'Erreur inconnue';
}

function mapComment(
  list: ForumComment[],
  id: number,
  update: (comment: ForumComment) => ForumComment,
): ForumComment[] {
  return list.map((comment) => {
    if (comment.id === id) return update(comment);
    if (comment.replies.length === 0) return comment;
    return { ...comment, replies: mapComment(comment.replies, id, update) };
  });
}

function findComment(list: ForumComment[], id: number): ForumComment | undefined {
  for (const comment of list) {
    if (comment.id === id) return comment;
    const found = findComment(comment.replies, id);
    if (found) return found;
  }
  return undefined;
}

const pendingLikes = new Set<string>();

export const useForumStore = create<ForumState>((set, get) => {
  const patchTopic = (id: number, patch: Partial<Topic>) =>
    set((state) =>
      state.topics[id] ? { topics: { ...state.topics, [id]: { ...state.topics[id], ...patch } } } : state,
    );

  const patchComment = (topicId: number, commentId: number, patch: Partial<ForumComment>) =>
    set((state) => ({
      comments: {
        ...state.comments,
        [topicId]: mapComment(state.comments[topicId] ?? [], commentId, (c) => ({ ...c, ...patch })),
      },
    }));

  const patchFeed = (key: string, patch: Partial<Feed>) =>
    set((state) => ({ feeds: { ...state.feeds, [key]: { ...(state.feeds[key] ?? emptyFeed), ...patch } } }));

  const fetchPage = async (params: FeedParams, cursor: string | null) => {
    const key = feedKey(params);
    patchFeed(key, { loading: true, error: null });
    try {
      const page = await forumApi.listTopics({ ...params, cursor });
      set((state) => {
        const known = cursor ? (state.feeds[key] ?? emptyFeed).ids : [];
        const fresh = page.items.map((t) => t.id).filter((id) => !known.includes(id));
        return {
          topics: { ...state.topics, ...Object.fromEntries(page.items.map((t) => [t.id, t])) },
          feeds: {
            ...state.feeds,
            [key]: {
              ids: [...known, ...fresh],
              nextCursor: page.nextCursor,
              loading: false,
              loaded: true,
              error: null,
            },
          },
        };
      });
    } catch (error) {
      patchFeed(key, { loading: false, loaded: true, error: errorMessage(error) });
    }
  };

  const toggleLike = async (
    target: LikeTarget,
    targetId: number,
    read: () => LikeState | undefined,
    write: (patch: LikeState) => void,
  ) => {
    const lockKey = `${target}:${targetId}`;
    const previous = read();
    if (!previous || pendingLikes.has(lockKey)) return;
    pendingLikes.add(lockKey);
    const liked = !previous.likedByMe;
    write({ likedByMe: liked, likesCount: Math.max(0, previous.likesCount + (liked ? 1 : -1)) });
    try {
      const result = await forumApi.setLike(target, targetId, liked);
      write({ likedByMe: result.liked, likesCount: result.likesCount });
    } catch {
      write({ likedByMe: previous.likedByMe, likesCount: previous.likesCount });
    } finally {
      pendingLikes.delete(lockKey);
    }
  };

  return {
    topics: {},
    comments: {},
    feeds: {},
    boxTags: [],

    loadBoxTags: async () => {
      if (get().boxTags.length > 0) return;
      try {
        set({ boxTags: await forumApi.boxTags() });
      } catch {}
    },

    loadFeed: async (params) => {
      if (get().feeds[feedKey(params)]?.loading) return;
      await fetchPage(params, null);
    },

    loadMore: async (params) => {
      const feed = get().feeds[feedKey(params)];
      if (!feed || feed.loading || !feed.nextCursor) return;
      await fetchPage(params, feed.nextCursor);
    },

    loadTopic: async (id) => {
      const { topic, comments } = await forumApi.getTopic(id);
      set((state) => ({
        topics: { ...state.topics, [id]: topic },
        comments: { ...state.comments, [id]: comments },
      }));
    },

    toggleTopicLike: (topicId) =>
      toggleLike(
        'topic',
        topicId,
        () => get().topics[topicId],
        (patch) => patchTopic(topicId, patch),
      ),

    toggleCommentLike: (topicId, commentId) =>
      toggleLike(
        'comment',
        commentId,
        () => findComment(get().comments[topicId] ?? [], commentId),
        (patch) => patchComment(topicId, commentId, patch),
      ),

    createTopic: async (input) => {
      const topic = await forumApi.createTopic(input);
      set((state) => ({ topics: { ...state.topics, [topic.id]: topic }, feeds: {} }));
      return topic;
    },

    addComment: async (topicId, input) => {
      const comment = await forumApi.createComment(topicId, input);
      set((state) => {
        const list = state.comments[topicId] ?? [];
        const next = input.parentId
          ? mapComment(list, input.parentId, (parent) => ({ ...parent, replies: [...parent.replies, comment] }))
          : [...list, comment];
        const topic = state.topics[topicId];
        return {
          comments: { ...state.comments, [topicId]: next },
          topics: topic
            ? { ...state.topics, [topicId]: { ...topic, commentsCount: topic.commentsCount + 1 } }
            : state.topics,
        };
      });
      return comment;
    },
  };
});
