import { type MessageDispatch } from './reducer';

/**
 * Commit bookkeeping shared by the chat store's message transcript and the
 * conversation mirror that React renders.
 *
 * Every streamed chunk commits into the transcript (the source of truth stays
 * synchronous for every reader). The mirror does not have to rebuild the
 * rendered list for each chunk, though: the last write's kind lets it tell a
 * burst of streamed text apart from any other transcript write and throttle
 * only the former.
 */
export interface MessageCommitSignal {
  /** Conversation bucket of the last transcript write. */
  bucket: string | undefined;
  /** Transcript writes that are not pure streamed content / reasoning. */
  other: number;
  /** Pure streamed content / reasoning writes (assistant `updateMessage`). */
  streaming: number;
}

let signal: MessageCommitSignal = { bucket: undefined, other: 0, streaming: 0 };
let streamingBucket: string | null = null;

/** Marks the next transcript commit for `bucket` as streamed content. */
export const markStreamingCommit = (bucket: string | null) => {
  streamingBucket = bucket;
};

/** Records one transcript write; consumes a pending streamed-content mark. */
export const noteTranscriptCommit = (bucket: string) => {
  const streaming = streamingBucket === bucket;
  streamingBucket = null;
  signal = streaming
    ? { bucket, other: signal.other, streaming: signal.streaming + 1 }
    : { bucket, other: signal.other + 1, streaming: signal.streaming };
};

export const getMessageCommitSignal = (): MessageCommitSignal => signal;

/** Test hook: clears the module-level counters between cases. */
export const resetMessageCommitSignal = () => {
  signal = { bucket: undefined, other: 0, streaming: 0 };
  streamingBucket = null;
};

const STREAM_UPDATE_KEYS = new Set(['content', 'reasoning']);

/**
 * Whether a dispatch is a pure streamed-content delta: an assistant
 * `updateMessage` that only carries the text / reasoning fields. Every other
 * dispatch (`createMessage`, `deleteMessage`, tools, status, metadata, …) is a
 * state change and is never coalesced.
 */
export const isStreamingContentUpdate = (
  payload: MessageDispatch,
  rawMessages: ReadonlyArray<{ id: string; role?: string }>,
): boolean => {
  if (payload.type !== 'updateMessage') return false;

  const keys = Object.keys(payload.value);
  if (keys.length === 0) return false;
  if (!keys.every((key) => STREAM_UPDATE_KEYS.has(key))) return false;

  const target = rawMessages.find((message) => message.id === payload.id);
  return target?.role === 'assistant';
};
