// @vitest-environment node
import type { TaskItem } from '@lobechat/types';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { DEFAULT_AUTO_CONTINUE_MESSAGE } from './autoContinue';
import { TaskLifecycleService } from './index';

const { cascadeOnCompletion, runTask } = vi.hoisted(() => ({
  cascadeOnCompletion: vi.fn().mockResolvedValue({ failed: [], paused: [], started: [] }),
  runTask: vi.fn().mockResolvedValue({}),
}));

vi.mock('@/server/services/taskRunner', () => ({
  TaskRunnerService: vi.fn(function () {
    return { cascadeOnCompletion, runTask };
  }),
}));

vi.mock('@/server/services/taskScheduler', () => ({
  createTaskSchedulerModule: () => ({
    cancelScheduled: vi.fn().mockResolvedValue(undefined),
    scheduleNextTopic: vi.fn().mockResolvedValue('msg-new'),
  }),
}));

const verifyFindByOperation = vi.fn().mockResolvedValue(undefined);
vi.mock('@/database/models/verifyRun', () => ({
  VerifyRunModel: vi.fn(function () {
    return { findByOperation: verifyFindByOperation };
  }),
}));

const goalFindByGraphTask = vi.fn().mockResolvedValue(undefined);
vi.mock('@/database/models/goal', () => ({
  GoalModel: vi.fn(function () {
    return { findByGraphTask: goalFindByGraphTask };
  }),
}));

vi.mock('@/business/server/task/notifyScheduledTaskResult', () => ({
  notifyScheduledTaskCompleted: vi.fn().mockResolvedValue(undefined),
  notifyScheduledTaskFailed: vi.fn().mockResolvedValue(undefined),
}));
vi.mock('@/business/server/task/notifyTaskRunFailed', () => ({
  notifyTaskRunFailed: vi.fn().mockResolvedValue(undefined),
}));
vi.mock('@/business/server/task/onTaskRunCompleted', () => ({
  onTaskRunCompleted: vi.fn().mockResolvedValue(undefined),
}));
vi.mock('@/business/server/task/onTaskSettled', () => ({
  onTaskSettled: vi.fn().mockResolvedValue(undefined),
}));
vi.mock('@/server/services/task/channelDelivery', () => ({
  postTaskRunToChannel: vi.fn().mockResolvedValue('posted'),
}));

const baseTask = (overrides: Partial<TaskItem> = {}): TaskItem =>
  ({
    automationMode: null,
    config: { autoContinue: { enabled: true } },
    context: {},
    error: null,
    heartbeatInterval: 30,
    heartbeatTimeout: 600,
    id: 'task-1',
    identifier: 'TASK-1',
    instruction: 'do the thing',
    name: 'demo',
    status: 'running',
    ...overrides,
  }) as unknown as TaskItem;

const doneParams = (operationId = 'op-1') => ({
  operationId,
  reason: 'done',
  taskId: 'task-1',
  taskIdentifier: 'TASK-1',
  topicId: 'topic-1',
});

describe('TaskLifecycleService.onTopicComplete — config.autoContinue', () => {
  let service: TaskLifecycleService;
  let updateStatus: ReturnType<typeof vi.fn>;
  let updateContext: ReturnType<typeof vi.fn>;
  let findById: ReturnType<typeof vi.fn>;
  let completeIfCompletionRequested: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    runTask.mockReset().mockResolvedValue({});
    verifyFindByOperation.mockReset().mockResolvedValue(undefined);
    service = new TaskLifecycleService({} as any, 'user-1');

    updateStatus = vi.fn().mockResolvedValue(null);
    updateContext = vi.fn().mockResolvedValue(null);
    findById = vi.fn();
    completeIfCompletionRequested = vi.fn();

    const taskModel = (service as any).taskModel;
    taskModel.updateStatus = updateStatus;
    taskModel.updateStatusIfCurrent = vi.fn();
    taskModel.completeIfCompletionRequested = completeIfCompletionRequested;
    taskModel.cancelIfCancellationRequested = vi.fn();
    taskModel.updateContext = updateContext;
    taskModel.findById = findById;
    taskModel.updateHeartbeat = vi.fn().mockResolvedValue(undefined);
    taskModel.getReviewConfig = vi.fn().mockReturnValue(undefined);
    taskModel.getCheckpointConfig = vi.fn().mockReturnValue({});
    taskModel.shouldPauseOnTopicComplete = vi.fn().mockReturnValue(true);
    (service as any).taskTopicModel.updateStatus = vi.fn().mockResolvedValue(undefined);
    (service as any).taskTopicModel.updateHandoffContent = vi.fn().mockResolvedValue(undefined);
    (service as any).briefModel.create = vi.fn().mockResolvedValue(undefined);
    (service as any).briefModel.hasUnresolvedUrgentByTask = vi.fn().mockResolvedValue(false);
    (service as any).systemAgentService.getUserLocale = vi.fn().mockResolvedValue('en-US');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('continues a task whose clean run ended without a completion request', async () => {
    findById.mockResolvedValue(baseTask());

    await service.onTopicComplete(doneParams());

    expect(runTask).toHaveBeenCalledWith({
      continueTopicId: 'topic-1',
      extraPrompt: DEFAULT_AUTO_CONTINUE_MESSAGE,
      taskId: 'task-1',
      wake: true,
    });
    expect(updateContext).toHaveBeenCalledWith('task-1', {
      continuation: { attempts: 1, lastAt: expect.any(String), lastOperationId: 'op-1' },
    });
    expect(updateStatus).not.toHaveBeenCalledWith('task-1', 'paused', expect.anything());
  });

  it('sends the configured message and counts consecutive continuations', async () => {
    findById.mockResolvedValue(
      baseTask({
        config: { autoContinue: { enabled: true, message: 'Please continue.' } },
        context: { continuation: { attempts: 2, lastOperationId: 'op-0' } },
      }),
    );

    await service.onTopicComplete(doneParams('op-1'));

    expect(runTask).toHaveBeenCalledWith(
      expect.objectContaining({ extraPrompt: 'Please continue.' }),
    );
    expect(updateContext).toHaveBeenCalledWith('task-1', {
      continuation: expect.objectContaining({ attempts: 3, lastOperationId: 'op-1' }),
    });
  });

  it('pauses for review when autoContinue is not enabled', async () => {
    findById.mockResolvedValue(baseTask({ config: {} }));

    await service.onTopicComplete(doneParams());

    expect(runTask).not.toHaveBeenCalled();
    expect(updateStatus).toHaveBeenCalledWith('task-1', 'paused', { error: null });
  });

  it('does not continue a task that requested completion', async () => {
    findById.mockResolvedValue(
      baseTask({ context: { completion: { requestedByOperationId: 'op-1' } } }),
    );
    completeIfCompletionRequested.mockResolvedValue({ id: 'task-1', status: 'completed' });

    await service.onTopicComplete(doneParams());

    expect(completeIfCompletionRequested).toHaveBeenCalledWith('task-1', 'op-1');
    expect(runTask).not.toHaveBeenCalled();
  });

  it('stops after maxAttempts and pauses for review', async () => {
    findById.mockResolvedValue(
      baseTask({
        config: { autoContinue: { enabled: true, maxAttempts: 2 } },
        context: { continuation: { attempts: 2, lastOperationId: 'op-0' } },
      }),
    );

    await service.onTopicComplete(doneParams());

    expect(runTask).not.toHaveBeenCalled();
    expect(updateStatus).toHaveBeenCalledWith('task-1', 'paused', { error: null });
  });

  it('does not start a second continuation for the same operation report', async () => {
    findById.mockResolvedValue(
      baseTask({ context: { continuation: { attempts: 1, lastOperationId: 'op-1' } } }),
    );

    await service.onTopicComplete(doneParams());

    expect(runTask).not.toHaveBeenCalled();
    expect(updateStatus).toHaveBeenCalledWith('task-1', 'paused', { error: null });
  });

  it('falls back to pause when the continuation run cannot start', async () => {
    runTask.mockRejectedValue(new Error('dispatch failed'));
    findById.mockResolvedValue(baseTask());

    await service.onTopicComplete(doneParams());

    expect(runTask).toHaveBeenCalled();
    expect(updateStatus).toHaveBeenCalledWith('task-1', 'paused', { error: null });
  });

  it('does not deliver the unfinished run to the creator when it is continued', async () => {
    findById.mockResolvedValue(baseTask());
    const bridge = vi.spyOn(service as any, 'bridgeResultToCreator').mockResolvedValue(undefined);

    await service.onTopicComplete(doneParams());

    expect(bridge).not.toHaveBeenCalled();
  });
});
