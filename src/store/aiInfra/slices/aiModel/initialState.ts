import { type AiProviderModelListItem, type LobeDefaultAiModelListItem } from 'model-bank';

import { createReplicaState, type ReplicaState } from '@/libs/replica';

export interface AIModelsState {
  /**
   * Replica view of the models of every visited provider
   * (`aiModelListMap[providerId]`). Read the active provider's list through
   * `aiModelSelectors`; the slice is the only writer.
   */
  aiModelListMap: Record<string, AiProviderModelListItem[]>;
  /** Replica bookkeeping of `aiModelListMap`. */
  aiModelListReplica: ReplicaState<AiProviderModelListItem[]>;
  aiModelLoadingIds: string[];
  builtinAiModelList: LobeDefaultAiModelListItem[];
  modelSearchKeyword: string;
}

export const initialAIModelState: AIModelsState = {
  aiModelListMap: {},
  aiModelListReplica: createReplicaState(),
  aiModelLoadingIds: [],
  builtinAiModelList: [],
  modelSearchKeyword: '',
};
