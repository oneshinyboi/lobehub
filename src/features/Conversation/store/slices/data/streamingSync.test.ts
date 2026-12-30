import type { UIChatMessage } from '@lobechat/types';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useChatStore } from '@/store/chat';
import { resetTranscripts } from '@/store/chat/slices/message/actions/testUtils';
import { resetMessageCommitSignal } from '@/store/chat/slices/message/streamingSignal';
import { messageMapKey } from '@/store/chat/utils/messageMapKey';

import { createStore } from '../../index';
import { STREAMING_SYNC_INTERVAL_MS } from './action';

vi.mock('@lobechat/conversation-flow', () => ({
  parse: (messages: UIChatMessage[]) => ({
    flatList: [...messages].sort((a, b) => a.createdAt - b.createdAt),
    messageMap: Object.fromEntries(messages.map((message) => [message.id, message])),
  }),
}));

const context = { agentId: 'agent-stream', threadId: null, topicId: 'topic-stream' };
const dispatchContext = { conversationContext: context };

const createConversationStore = () => createStore({ context });

const createAssistant = (store: ReturnType<typeof createConversationStore>) => {
  store.getState().internal_dispatchMessage({
    id: 'assistant-1',
    type: 'createMessage',
    value: { agentId: context.agentId, content: '', role: 'assistant' },
  });
};

const streamContent = (content: string) =>
  useChatStore
    .getState()
    .internal_dispatchMessage(
      { id: 'assistant-1', type: 'updateMessage', value: { content } },
      dispatchContext,
    );

const contentsOf = (store: ReturnType<typeof createConversationStore>) =>
  store.getState().displayMessages.map((message) => message.content);

describe('streaming mirror cadence', () => {
  const cleanups: Array<() => void> = [];

  beforeEach(() => {
    vi.useFakeTimers();
    resetTranscripts();
    resetMessageCommitSignal();
  });

  afterEach(() => {
    for (const cleanup of cleanups.splice(0)) cleanup();
    vi.useRealTimers();
    resetTranscripts();
    resetMessageCommitSignal();
  });

  it('coalesces streamed content deltas into one mirror and lands the final content exactly', () => {
    const store = createConversationStore();
    createAssistant(store);

    const seen: string[][] = [];
    const unsubscribe = store.subscribe((state, prev) => {
      if (state.displayMessages !== prev.displayMessages) seen.push(contentsOf(store));
    });
    cleanups.push(unsubscribe);

    // Three chunks land within one interval; the chat store is already exact.
    streamContent('a');
    store.getState().internal_syncChatTranscript();
    streamContent('ab');
    store.getState().internal_syncChatTranscript();
    streamContent('abc');
    store.getState().internal_syncChatTranscript();

    // The rendered transcript has not rebuilt for any intermediate chunk yet.
    expect(contentsOf(store)).toEqual(['']);
    expect(useChatStore.getState().dbMessagesMap[messageMapKey(context)][0].content).toBe('abc');

    vi.advanceTimersByTime(STREAMING_SYNC_INTERVAL_MS);

    // One mirror with the latest chunk, never the intermediate texts.
    expect(seen).toEqual([['abc']]);
    expect(contentsOf(store)).toEqual(['abc']);
  });

  it('throttles a continuous burst to a bounded cadence below the chunk rate', () => {
    const store = createConversationStore();
    createAssistant(store);

    const bucket = messageMapKey(context);
    let renders = 0;
    const unsubscribeChat = useChatStore.subscribe((state, prev) => {
      if (state.dbMessagesMap[bucket] !== prev.dbMessagesMap[bucket]) {
        store.getState().internal_syncChatTranscript();
      }
    });
    const unsubscribeStore = store.subscribe((state, prev) => {
      if (state.displayMessages !== prev.displayMessages) renders += 1;
    });
    cleanups.push(unsubscribeChat, unsubscribeStore);

    let content = '';
    // 25 chunks/s for half a second.
    for (let chunk = 0; chunk < 12; chunk++) {
      content += `chunk-${chunk} `;
      streamContent(content);
      vi.advanceTimersByTime(40);
    }

    // 12 chunks (480ms) render at most once per interval (~5), far below 12.
    expect(renders).toBeLessThanOrEqual(Math.ceil(480 / STREAMING_SYNC_INTERVAL_MS));
    expect(renders).toBeLessThan(12);

    vi.advanceTimersByTime(STREAMING_SYNC_INTERVAL_MS);
    expect(contentsOf(store)).toEqual([content]);
  });

  it('mirrors non-streaming dispatches immediately and does not drop them', () => {
    const store = createConversationStore();
    createAssistant(store);

    streamContent('streamed');
    store.getState().internal_syncChatTranscript();
    expect(contentsOf(store)).toEqual(['']);

    // A non-streaming update (metadata / finish) mirrors synchronously and
    // brings the pending streamed text with it.
    useChatStore.getState().internal_dispatchMessage(
      {
        id: 'assistant-1',
        type: 'updateMessage',
        value: { content: 'final answer', metadata: { finishType: 'done' } },
      },
      dispatchContext,
    );
    store.getState().internal_syncChatTranscript();
    expect(contentsOf(store)).toEqual(['final answer']);
    expect(store.getState().displayMessages[0].metadata?.finishType).toBe('done');

    // A delete also mirrors synchronously (never held behind the batch).
    streamContent('should vanish');
    useChatStore
      .getState()
      .internal_dispatchMessage({ id: 'assistant-1', type: 'deleteMessage' }, dispatchContext);
    store.getState().internal_syncChatTranscript();
    expect(store.getState().displayMessages).toHaveLength(0);
  });

  it('does not delay content edits of non-assistant rows', () => {
    const store = createConversationStore();
    store.getState().internal_dispatchMessage({
      id: 'user-1',
      type: 'createMessage',
      value: { agentId: context.agentId, content: 'hello', role: 'user' },
    });

    store.getState().internal_dispatchMessage({
      id: 'user-1',
      type: 'updateMessage',
      value: { content: 'edited' },
    });

    expect(contentsOf(store)).toEqual(['edited']);
  });

  it('coalesces reasoning-only deltas too but flushes them on a create', () => {
    const store = createConversationStore();
    createAssistant(store);

    useChatStore
      .getState()
      .internal_dispatchMessage(
        { id: 'assistant-1', type: 'updateMessage', value: { reasoning: { content: 'think' } } },
        dispatchContext,
      );
    store.getState().internal_syncChatTranscript();
    expect(store.getState().displayMessages[0].reasoning?.content).toBeUndefined();

    useChatStore.getState().internal_dispatchMessage(
      {
        id: 'tool-1',
        type: 'createMessage',
        value: { agentId: context.agentId, content: 'tool', parentId: 'assistant-1', role: 'tool' },
      },
      dispatchContext,
    );
    store.getState().internal_syncChatTranscript();
    expect(store.getState().displayMessages[0].reasoning?.content).toBe('think');
  });
});
