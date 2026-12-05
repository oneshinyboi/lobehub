'use client';

import { memo } from 'react';

import { useWorkspaceMentionNotifier } from './useWorkspaceMentionNotifier';

/** Pops a system or browser notification when a workspace member @-mentions the user. */
const WorkspaceMentionNotifier = memo(() => {
  useWorkspaceMentionNotifier();

  return null;
});

WorkspaceMentionNotifier.displayName = 'WorkspaceMentionNotifier';

export default WorkspaceMentionNotifier;
