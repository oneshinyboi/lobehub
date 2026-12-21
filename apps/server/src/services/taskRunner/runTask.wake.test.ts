import { beforeEach, describe, expect, it, vi } from 'vitest';

import { TaskModel } from '@/database/models/task';
import { TaskTopicModel } from '@/database/models/taskTopic';

import { TaskRunnerService } from './index';

const mocks = vi.hoisted(() => ({
  buildTaskPrompt: vi.fn(),
  execAgent: vi.fn(),
  getAgentAgencyConfig: vi.fn(),
  getAgentModelConfig: vi.fn(),
}));

vi.mock('@/database/models/task', () => ({ TaskModel: vi.fn() }));
vi.mock('@/database/models/taskTopic', () => ({ TaskTopicModel: vi.fn() }));
vi.mock('@/database/models/agent', () => ({
  AgentModel: vi.fn().mockImplementation(function () {
    return {
      getAgentAgencyConfig: mocks.getAgentAgencyConfig,
      getAgentModelConfig: mocks.getAgentModelConfig,
    };
  }),
}));
vi.mock('@/database/models/brief', () => ({ BriefModel: vi.fn() }));
vi.mock('@/database/models/topic', () => ({
  TopicModel: vi.fn().mockImplementation(function () {
    return {
      findById: vi.fn().mockResolvedValue({ id: 'tpc-1', metadata: {} }),
      updateMetadata: vi.fn().mockResolvedValue([]),
    };
  }),
}));
vi.mock('@/server/services/aiAgent', () => ({
  AiAgentService: vi.fn().mockImplementation(function () {
    return { execAgent: mocks.execAgent, interruptTask: vi.fn() };
  }),
}));
vi.mock('@/server/services/taskLifecycle', () => ({
  TaskLifecycleService: vi.fn().mockImplementation(function () {
    return { onTopicComplete: vi.fn() };
  }),
}));
vi.mock('./buildTaskPrompt', () => ({
  buildTaskPrompt: mocks.buildTaskPrompt,
}));

describe('TaskRunnerService.runTask wake', () => {
  const db = {
    transaction: async (fn: (tx: unknown) => Promise<unknown>) => fn(db),
  } as any;
  let taskModel: Record<string, ReturnType<typeof vi.fn>>;
  let taskTopicModel: Record<string, ReturnType<typeof vi.fn>>;

  const setupTask = (status = 'completed') => {
    const task = {
      assigneeAgentId: 'agt_impl',
      config: { model: 'gpt-5', provider: 'openai' },
      id: 'task-1',
      identifier: 'T-1',
      status,
      totalTopics: 1,
    };
    taskModel = {
      findById: vi
        .fn()
        .mockResolvedValueOnce({ ...task })
        .mockResolvedValue({ ...task, status: 'running' }),
      getCheckpointConfig: vi.fn().mockReturnValue({}),
      getReviewConfig: vi.fn().mockReturnValue(undefined),
      incrementTopicCount: vi.fn(),
      lockForUpdate: vi.fn().mockResolvedValue(true),
      update: vi.fn(),
      updateCurrentTopic: vi.fn(),
      updateHeartbeat: vi.fn(),
      updateStatus: vi.fn(),
      updateStatusIfCurrent: vi.fn().mockResolvedValue({ ...task, status: 'running' }),
      updateTaskConfig: vi.fn(),
    };
    vi.mocked(TaskModel).mockImplementation(function () {
      return taskModel as any;
    });
    taskTopicModel = {
      add: vi.fn(),
      findByTaskId: vi.fn().mockResolvedValue([]),
      updateOperationId: vi.fn(),
      updateStatus: vi.fn(),
    };
    vi.mocked(TaskTopicModel).mockImplementation(function () {
      return taskTopicModel as any;
    });
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.execAgent.mockResolvedValue({ operationId: 'op-wake', success: true, topicId: 'tpc-1' });
    mocks.getAgentModelConfig.mockResolvedValue({ model: 'gpt-5', provider: 'openai' });
    mocks.getAgentAgencyConfig.mockResolvedValue(undefined);
  });

  it('sends only the wake message and attributes it to the calling operation', async () => {
    setupTask();

    await new TaskRunnerService(db, 'user-1').runTask({
      continueTopicId: 'tpc-1',
      extraPrompt: 'The contract was revised; resume this attempt.',
      sourceOperationId: 'op_planner',
      taskId: 'task-1',
      wake: true,
    });

    expect(mocks.buildTaskPrompt).not.toHaveBeenCalled();
    const [params] = mocks.execAgent.mock.calls[0];
    expect(params.prompt).toBe('The contract was revised; resume this attempt.');
    expect(params.sourceOperationId).toBe('op_planner');
    expect(params.appContext).toEqual({ topicId: 'tpc-1' });
    expect(params).not.toHaveProperty('fileIds');
    expect(taskModel.updateStatusIfCurrent).toHaveBeenCalledWith(
      'task-1',
      'completed',
      'running',
      expect.objectContaining({ error: null }),
    );
  });

  it('does not attribute a normal run from a source operation', async () => {
    setupTask('backlog');
    mocks.buildTaskPrompt.mockResolvedValue({
      acceptanceEnabled: false,
      fileIds: [],
      prompt: 'full task brief',
    });

    await new TaskRunnerService(db, 'user-1').runTask({
      sourceOperationId: 'op_planner',
      taskId: 'task-1',
    });

    expect(mocks.buildTaskPrompt).toHaveBeenCalledTimes(1);
    const [params] = mocks.execAgent.mock.calls[0];
    expect(params.prompt).toBe('full task brief');
    expect(params).not.toHaveProperty('sourceOperationId');
  });

  it('rejects a wake without a continuation topic or message', async () => {
    setupTask();

    await expect(
      new TaskRunnerService(db, 'user-1').runTask({
        extraPrompt: 'hello',
        taskId: 'task-1',
        wake: true,
      }),
    ).rejects.toMatchObject({ code: 'BAD_REQUEST' });
    await expect(
      new TaskRunnerService(db, 'user-1').runTask({
        continueTopicId: 'tpc-1',
        taskId: 'task-1',
        wake: true,
      }),
    ).rejects.toMatchObject({ code: 'BAD_REQUEST' });
    expect(mocks.execAgent).not.toHaveBeenCalled();
  });
});
