import { describe, expect, it } from 'vitest';

import {
  getMessageCommitSignal,
  isStreamingContentUpdate,
  markStreamingCommit,
  noteTranscriptCommit,
  resetMessageCommitSignal,
} from './streamingSignal';

const rows = [
  { id: 'assistant-1', role: 'assistant' },
  { id: 'user-1', role: 'user' },
  { id: 'assistant-group', role: 'assistantGroup' },
];

describe('isStreamingContentUpdate', () => {
  it('recognizes assistant content / reasoning deltas', () => {
    expect(
      isStreamingContentUpdate(
        { id: 'assistant-1', type: 'updateMessage', value: { content: 'abc' } },
        rows,
      ),
    ).toBe(true);
    expect(
      isStreamingContentUpdate(
        { id: 'assistant-1', type: 'updateMessage', value: { reasoning: { content: '...' } } },
        rows,
      ),
    ).toBe(true);
  });

  it('rejects every other dispatch kind', () => {
    // Other message payload fields (tools, metadata, status, error) are state.
    expect(
      isStreamingContentUpdate(
        { id: 'assistant-1', type: 'updateMessage', value: { content: 'abc', metadata: {} } },
        rows,
      ),
    ).toBe(false);
    // Non-assistant rows (e.g. user edits) are not streamed deltas.
    expect(
      isStreamingContentUpdate(
        { id: 'user-1', type: 'updateMessage', value: { content: 'edited' } },
        rows,
      ),
    ).toBe(false);
    expect(
      isStreamingContentUpdate(
        {
          id: 'assistant-1',
          type: 'addMessageTool',
          value: {
            apiName: 'search',
            arguments: '{}',
            id: 'tool-1',
            identifier: 'search',
            type: 'default',
          },
        },
        rows,
      ),
    ).toBe(false);
    expect(isStreamingContentUpdate({ id: 'assistant-1', type: 'deleteMessage' }, rows)).toBe(
      false,
    );
    // Unknown ids are not streamed (the reducer would no-op anyway).
    expect(
      isStreamingContentUpdate(
        { id: 'missing', type: 'updateMessage', value: { content: 'abc' } },
        rows,
      ),
    ).toBe(false);
  });
});

describe('commit signal', () => {
  it('counts marked writes as streaming and everything else as other', () => {
    resetMessageCommitSignal();

    markStreamingCommit('bucket-a');
    noteTranscriptCommit('bucket-a');
    markStreamingCommit('bucket-a');
    noteTranscriptCommit('bucket-a');
    noteTranscriptCommit('bucket-a');
    markStreamingCommit('bucket-b');
    noteTranscriptCommit('bucket-a');

    expect(getMessageCommitSignal()).toEqual({ bucket: 'bucket-a', other: 2, streaming: 2 });
    resetMessageCommitSignal();
  });
});
