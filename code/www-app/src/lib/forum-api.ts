import { ApiError, apiRequest } from '@/lib/api';

export type FeedSort = 'recent' | 'popular';

export type ForumAuthor = {
  id: number;
  username: string;
  displayName: string;
  avatarKey: string | null;
};

export type ForumTag = { id: number; name: string; theme: string; level: number };

export type ForumImage = { key: string; url?: string };

export type Topic = {
  id: number;
  title: string;
  body: string;
  status: string;
  isPinned: boolean;
  isStaff: boolean;
  likesCount: number;
  commentsCount: number;
  likedByMe: boolean;
  createdAt: string;
  tag: ForumTag | null;
  author: ForumAuthor;
  images: ForumImage[];
};

export type ForumComment = {
  id: number;
  parentId: number | null;
  author: ForumAuthor;
  body: string;
  imageKey: string | null;
  imageUrl?: string;
  status: string;
  likesCount: number;
  likedByMe: boolean;
  createdAt: string;
  replies: ForumComment[];
};

export type LikeTarget = 'topic' | 'comment';

export type ReportReason = 'spam' | 'inappropriate' | 'harassment' | 'other';

export const reportReasons: { id: ReportReason; label: string }[] = [
  { id: 'spam', label: 'Spam ou publicité' },
  { id: 'inappropriate', label: 'Contenu inapproprié' },
  { id: 'harassment', label: 'Harcèlement' },
  { id: 'other', label: 'Autre' },
];

export type TopicPage = { items: Topic[]; nextCursor: string | null };

export type BoxTag = { id: number; name: string; theme: string };

export type PresignedUpload = { key: string; url: string; contentType: string; readUrl?: string };

const BASE = '/v1/app/forum';

function normalizeTopic(topic: Topic): Topic {
  return { ...topic, images: topic.images ?? [] };
}

function normalizeComment(comment: ForumComment): ForumComment {
  return { ...comment, replies: (comment.replies ?? []).map(normalizeComment) };
}

export function authorName(author: ForumAuthor): string {
  return author.displayName || author.username;
}

export const forumApi = {
  listTopics: async (params: {
    sort: FeedSort;
    tag: number | null;
    mine: boolean;
    cursor: string | null;
  }): Promise<TopicPage> => {
    const query = new URLSearchParams({ sort: params.sort });
    if (params.tag !== null) query.set('tag', String(params.tag));
    if (params.mine) query.set('mine', 'true');
    if (params.cursor) query.set('cursor', params.cursor);
    const page = await apiRequest<TopicPage>(`${BASE}/topics?${query.toString()}`);
    return { items: (page.items ?? []).map(normalizeTopic), nextCursor: page.nextCursor ?? null };
  },

  getTopic: async (id: number): Promise<{ topic: Topic; comments: ForumComment[] }> => {
    const data = await apiRequest<{ topic: Topic; comments: ForumComment[] }>(`${BASE}/topics/${id}`);
    return { topic: normalizeTopic(data.topic), comments: (data.comments ?? []).map(normalizeComment) };
  },

  createTopic: async (input: {
    title: string;
    body: string;
    imageKeys: string[];
    boxPlanId?: number;
  }): Promise<Topic> =>
    normalizeTopic(await apiRequest<Topic>(`${BASE}/topics`, { method: 'POST', body: input })),

  createComment: async (
    topicId: number,
    input: { body: string; parentId?: number; imageKey?: string },
  ): Promise<ForumComment> =>
    normalizeComment(
      await apiRequest<ForumComment>(`${BASE}/topics/${topicId}/comments`, { method: 'POST', body: input }),
    ),

  setLike: (targetType: LikeTarget, targetId: number, liked: boolean) =>
    apiRequest<{ liked: boolean; likesCount: number }>(`${BASE}/likes`, {
      method: liked ? 'PUT' : 'DELETE',
      body: { targetType, targetId },
    }),

  reportContent: (input: { targetType: LikeTarget; targetId: number; reason: ReportReason; details?: string }) =>
    apiRequest<{ reported: boolean }>(`${BASE}/reports`, { method: 'POST', body: input }),

  presignUpload: (contentType: string, size: number) =>
    apiRequest<PresignedUpload>(`${BASE}/uploads`, { method: 'POST', body: { contentType, size } }),

  boxTags: async (): Promise<BoxTag[]> => {
    const catalogue = await apiRequest<{ boxPlans: BoxTag[] | null }>('/v1/app/catalogue');
    return (catalogue.boxPlans ?? []).map(({ id, name, theme }) => ({ id, name, theme }));
  },
};

function putWithProgress(url: string, blob: Blob, contentType: string, onProgress: (ratio: number) => void) {
  return new Promise<void>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', url);
    xhr.setRequestHeader('Content-Type', contentType);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(event.loaded / event.total);
    };
    xhr.onload = () =>
      xhr.status >= 200 && xhr.status < 300
        ? resolve()
        : reject(new ApiError(xhr.status, "Échec de l'envoi de la photo"));
    xhr.onerror = () => reject(new ApiError(0, "Échec de l'envoi de la photo"));
    xhr.send(blob);
  });
}

export async function uploadForumImage(
  uri: string,
  mimeType: string | null | undefined,
  onProgress: (ratio: number) => void,
): Promise<string> {
  const blob = await (await fetch(uri)).blob();
  const contentType = mimeType || blob.type || 'image/jpeg';
  const presigned = await forumApi.presignUpload(contentType, blob.size);
  await putWithProgress(presigned.url, blob, contentType, onProgress);
  onProgress(1);
  return presigned.key;
}
