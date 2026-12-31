import type { TaskContext, TaskItem } from '@lobechat/types';
import { readTaskAutoContinue } from '@lobechat/types';
import debug from 'debug';

import type { TaskModel } from '@/database/models/task';
import type { LobeChatDatabase } from '@/database/type';

const log = debug('task-lifecycle:auto-continue');

/** The prompt sent into the topic when a turn ended without a completion request. */
export const DEFAULT_AUTO_CONTINUE_MESSAGE =
  'Your previous turn ended without requesting completion of this task. ' +
  'Continue now: if the work is done, run the completion step your task instructions require; ' +
  'if not, keep working; if you are blocked, state the blocker.';

/** Everything the continuation needs from `TaskLifecycleService`. */
export interface AutoContinueHost {
  db: LobeChatDatabase;
  taskModel: TaskModel;
  userId: string;
  workspaceId?: string;
}

/**
 * Continue a one-shot task whose clean run ended without a completion request.
 *
 * `config.autoContinue` opts the task in (`{ enabled: true, maxAttempts?, message? }`).
 * The lifecycle has already settled the run row and generated the handoff; this
 * starts a new operation on the same topic through the same wake path
 * `lh task run --continue <topic> --wake -p <message>` uses, so the task stays
 * `running` instead of being paused for review.
 *
 * Returns true when a continuation run was started. Every failure is non-fatal:
 * the caller then falls through to the normal pause-for-review transition.
 */
export const autoContinueUnfinishedTask = async (
  host: AutoContinueHost,
  task: TaskItem,
  operationId: string,
  topicId?: string,
): Promise<boolean> => {
  if (!topicId) return false;
  const config = readTaskAutoContinue(task.config);
  if (!config) return false;

  const continuation = (task.context as TaskContext | null)?.continuation ?? {};
  // A redelivered report for the same run must not start a second continuation.
  if (continuation.lastOperationId === operationId) return false;
  const attempts = continuation.attempts ?? 0;
  const { maxAttempts } = config;
  if (typeof maxAttempts === 'number' && attempts >= maxAttempts) return false;

  const message = config.message?.trim() || DEFAULT_AUTO_CONTINUE_MESSAGE;

  // Recorded before the run starts: the guard above is durable through the
  // context row, and the counter stays visible in the task context.
  await host.taskModel.updateContext(task.id, {
    continuation: {
      attempts: attempts + 1,
      lastAt: new Date().toISOString(),
      lastOperationId: operationId,
    },
  });

  try {
    const { TaskRunnerService } = await import('@/server/services/taskRunner');
    await new TaskRunnerService(host.db, host.userId, host.workspaceId).runTask({
      continueTopicId: topicId,
      extraPrompt: message,
      taskId: task.id,
      wake: true,
    });
    log(
      'task=%s continued after an unrequested turn end (attempt %d)',
      task.identifier,
      attempts + 1,
    );
    return true;
  } catch (error) {
    log('task=%s auto-continue failed: %O', task.identifier, error);
    return false;
  }
};
