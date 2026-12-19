'use client';

import { type ReactNode } from 'react';

import { useWorkspaceUrlSync } from '@/features/Workspace/useWorkspaceUrlSync';

export default function BusinessGlobalProvider({ children }: { children: ReactNode }) {
  useWorkspaceUrlSync();

  return children;
}
