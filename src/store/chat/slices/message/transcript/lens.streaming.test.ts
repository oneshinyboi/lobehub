import { parse } from '@lobechat/conversation-flow';
import { beforeEach, describe, expect, it } from 'vitest';

import { useChatStore } from '@/store/chat';
import { resetTranscripts } from '@/store/chat/slices/message/actions/testUtils';
import { resetMessageCommitSignal } from '@/store/chat/slices/message/streamingSignal';
import { messageMapKey } from '@/store/chat/utils/messageMapKey';

const context = { agentId: 'agent-lens', threadId: null, topicId: 'topic-lens' };
const dispatchContext = { conversationContext: context };
const bucket = messageMapKey(context);

const createConversation = () => {
  const store = useChatStore.getState();
  store.internal_dispatchMessage(
    {
      id: 'user-1',
      type: 'createMessage',
      value: { agentId: context.agentId, content: 'question', role: 'user' },
    },
    dispatchContext,
  );
  store.internal_dispatchMessage(
    {
      id: 'assistant-1',
      type: 'createMessage',
      value: { agentId: context.agentId, content: 'answer', role: 'assistant' },
    },
    dispatchContext,
  );
};

const flatList = () => useChatStore.getState().messagesMap[bucket];
const rows = () => useChatStore.getState().dbMessagesMap[bucket] ?? [];
const freshParse = () => parse(rows(), undefined, { threadId: undefined }).flatList;

describe('transcript lens incremental flat list', () => {
  beforeEach(() => {
    resetTranscripts();
    resetMessageCommitSignal();
  });

  it('patches a streamed assistant content delta without re-parsing the bucket', () => {
    createConversation();
    const before = flatList();
    const assistantIndex = before.findIndex((message) => message.id === 'assistant-1');
    expect(assistantIndex).toBeGreaterThanOrEqual(0);

    useChatStore
      .getState()
      .internal_dispatchMessage(
        { id: 'assistant-1', type: 'updateMessage', value: { content: 'answer plus more text' } },
        dispatchContext,
      );

    const after = flatList();
    // Every other message keeps its object identity (no whole-bucket re-parse).
    for (let index = 0; index < after.length; index++) {
      if (index === assistantIndex) continue;
      expect(after[index]).toBe(before[index]);
    }
    // The updated entry equals what a full parse would have produced.
    expect(after[assistantIndex]).toEqual(freshParse()[assistantIndex]);
    expect(after[assistantIndex].content).toBe('answer plus more text');
  });

  it('patches reasoning-only deltas the same way', () => {
    createConversation();
    const before = flatList();
    const assistantIndex = before.findIndex((message) => message.id === 'assistant-1');

    useChatStore
      .getState()
      .internal_dispatchMessage(
        { id: 'assistant-1', type: 'updateMessage', value: { reasoning: { content: 'thinking' } } },
        dispatchContext,
      );

    const after = flatList();
    expect(after[assistantIndex]).toEqual(freshParse()[assistantIndex]);
    expect(after[assistantIndex].reasoning?.content).toBe('thinking');
    for (let index = 0; index < after.length; index++) {
      if (index === assistantIndex) continue;
      expect(after[index]).toBe(before[index]);
    }
  });

  it('falls back to a full parse when the change is not a plain text delta', () => {
    createConversation();
    const before = flatList();

    // Adding a tool changes the assistant row into an assistantGroup with children.
    useChatStore.getState().internal_dispatchMessage(
      {
        id: 'assistant-1',
        type: 'addMessageTool',
        value: {
          apiName: 'search',
          arguments: '{}',
          id: 'call-1',
          identifier: 'search',
          type: 'default',
        },
      },
      dispatchContext,
    );

    const after = flatList();
    expect(after).toEqual(freshParse());
    // The tool turns the assistant into an assistantGroup with a child block —
    // not a plain top-level assistant entry anymore.
    expect(after.some((message) => message.role === 'assistantGroup')).toBe(true);
    expect(after).not.toBe(before);
  });
});
