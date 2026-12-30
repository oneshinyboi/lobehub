import { parse } from '@lobechat/conversation-flow';
import { type UIChatMessage } from '@lobechat/types';

import { type ReplicaLens } from '@/libs/replica';
import {
  type ConversationMessagePage,
  transcriptBucketOf,
  transcriptOf,
} from '@/services/message/replica';
import { type ChatStore } from '@/store/chat/store';

const isSupervisorRow = (message: UIChatMessage) =>
  message.metadata?.isSupervisor === true || message.metadata?.orchestrationRole === 'supervisor';

/**
 * Whether `flatList` contains `messageId` anywhere other than its top-level
 * entry (a group's children, a compressed group's members, …). When it does,
 * patching only the top-level entry would leave a stale copy behind.
 */
const isNestedInFlatList = (flatList: UIChatMessage[], messageId: string, skipIndex: number) => {
  const contains = (message: UIChatMessage): boolean =>
    message.id === messageId ||
    (message.children?.some((child) => child.id === messageId) ?? false) ||
    (message.compressedMessages?.some(contains) ?? false) ||
    (message.members?.some(contains) ?? false);

  for (let index = 0; index < flatList.length; index++) {
    if (index === skipIndex) continue;
    const entry = flatList[index];
    if (
      contains(entry) ||
      (entry.compressedMessages?.some(contains) ?? false) ||
      (entry.members?.some(contains) ?? false)
    )
      return true;
  }
  return false;
};

/**
 * A streamed chunk only grows one assistant row's text / reasoning. The parsed
 * flat list's shape does not change for that, so patch the previous flat list
 * instead of re-parsing the whole bucket on every chunk. Returns `undefined`
 * whenever the change could alter structure or derived content, and the
 * caller falls back to a full `parse`.
 */
const patchStreamedAssistant = (
  state: ChatStore,
  bucket: string,
  items: UIChatMessage[],
): UIChatMessage[] | undefined => {
  const prevItems = state.dbMessagesMap[bucket];
  const prevFlatList = state.messagesMap[bucket];
  if (!prevItems || !prevFlatList || prevItems.length !== items.length) return undefined;

  let changedIndex = -1;
  for (let index = 0; index < items.length; index++) {
    if (items[index] === prevItems[index]) continue;
    if (changedIndex !== -1) return undefined;
    changedIndex = index;
  }
  if (changedIndex === -1) return undefined;

  const prevRow = prevItems[changedIndex];
  const nextRow = items[changedIndex];
  if (prevRow.id !== nextRow.id || nextRow.role !== 'assistant') return undefined;
  if (typeof nextRow.content !== 'string') return undefined;
  if (isSupervisorRow(nextRow)) return undefined;

  // Every non-text field must keep its reference (structural / metadata change
  // → full parse). `updatedAt` is bumped by every reducer write.
  const prevFields = prevRow as unknown as Record<string, unknown>;
  const nextFields = nextRow as unknown as Record<string, unknown>;
  const keys = new Set([...Object.keys(prevFields), ...Object.keys(nextFields)]);
  for (const key of keys) {
    if (key === 'content' || key === 'reasoning' || key === 'updatedAt') continue;
    if (prevFields[key] !== nextFields[key]) return undefined;
  }

  const flatIndex = prevFlatList.findIndex((message) => message.id === nextRow.id);
  if (flatIndex < 0) return undefined;
  const prevEntry = prevFlatList[flatIndex];
  if (prevEntry.role !== 'assistant' || prevEntry.content !== prevRow.content) return undefined;
  if (prevEntry.children?.length || prevEntry.tools?.length) return undefined;
  if (isNestedInFlatList(prevFlatList, nextRow.id, flatIndex)) return undefined;

  const nextFlatList = prevFlatList.slice();
  nextFlatList[flatIndex] = {
    ...prevEntry,
    content: nextRow.content,
    reasoning: nextRow.reasoning,
    updatedAt: nextRow.updatedAt,
  };
  return nextFlatList;
};

/** Paging bookkeeping of one transcript entry; its rows live in `dbMessagesMap`. */
export type TranscriptPaging = Omit<ConversationMessagePage, 'items'>;

const NO_PAGING = {} as TranscriptPaging;

const buckets = new Map<string, ReturnType<typeof transcriptBucketOf>>();

/** The bucket an entry key renders into (memoized: read on every streamed chunk). */
export const bucketOfKey = (key: string) => {
  let bucket = buckets.get(key);
  if (!bucket) buckets.set(key, (bucket = transcriptBucketOf(key)));
  return bucket;
};

const omitKey = <T>(record: Record<string, T>, key: string) => {
  if (!(key in record)) return record;
  const next = { ...record };
  delete next[key];
  return next;
};

/**
 * The chat store's transcript view: rows stay in `dbMessagesMap[bucket]` where
 * every reader expects them, the parsed `messagesMap[bucket]` is derived in the
 * same commit, and the paging bookkeeping sits beside them per entry key.
 */
export const createTranscriptLens = (): ReplicaLens<ChatStore, ConversationMessagePage> => {
  // Stable value identity per (rows, paging) pair, so repeated reads of an
  // unchanged entry compare equal.
  const views = new WeakMap<UIChatMessage[], WeakMap<object, ConversationMessagePage>>();
  const remember = (items: UIChatMessage[], paging: object, view: ConversationMessagePage) => {
    let byPaging = views.get(items);
    if (!byPaging) views.set(items, (byPaging = new WeakMap()));
    byPaging.set(paging, view);
    return view;
  };

  return {
    clear: (state) => {
      const dbMessagesMap = { ...state.dbMessagesMap };
      const messagesMap = { ...state.messagesMap };
      for (const key of Object.keys(state.messagePagingMap)) {
        const { bucket } = bucketOfKey(key);
        delete dbMessagesMap[bucket];
        delete messagesMap[bucket];
      }
      return { dbMessagesMap, messagePagingMap: {}, messagesMap };
    },
    get: (state, key) => {
      const items = state.dbMessagesMap[bucketOfKey(key).bucket];
      if (!items) return undefined;
      const paging = state.messagePagingMap[key];
      return (
        views.get(items)?.get(paging ?? NO_PAGING) ??
        remember(items, paging ?? NO_PAGING, paging ? { ...paging, items } : transcriptOf(items))
      );
    },
    keys: (state) => Object.keys(state.messagePagingMap),
    set: (state, key, data) => {
      const { bucket, threadId } = bucketOfKey(key);
      if (!data)
        return {
          dbMessagesMap: omitKey(state.dbMessagesMap, bucket),
          messagePagingMap: omitKey(state.messagePagingMap, key),
          messagesMap: omitKey(state.messagesMap, bucket),
        };

      const { items, ...paging } = data;
      remember(items, paging, data);
      const sameRows = state.dbMessagesMap[bucket] === items && !!state.messagesMap[bucket];
      return {
        dbMessagesMap: sameRows ? state.dbMessagesMap : { ...state.dbMessagesMap, [bucket]: items },
        messagePagingMap: { ...state.messagePagingMap, [key]: paging },
        // The key's thread decides which threaded rows render (see conversation-flow `ThreadScope`).
        messagesMap: sameRows
          ? state.messagesMap
          : {
              ...state.messagesMap,
              [bucket]:
                patchStreamedAssistant(state, bucket, items) ??
                parse(items, undefined, { threadId: threadId ?? undefined }).flatList,
            },
      };
    },
  };
};
