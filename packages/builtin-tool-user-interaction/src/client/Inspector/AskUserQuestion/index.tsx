'use client';

import {
  type AskUserQuestionResultState,
  normalizeAskUserQuestions,
  resolveAskUserAnswers,
  summarizeAskUserAnswers,
} from '@lobechat/shared-tool-ui/ask-user';
import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { inspectorTextStyles } from '@lobechat/shared-tool-ui/styles';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import type { AskUserQuestionArgs } from '../../../types';

const styles = stylex.create({
  chip: {
    overflow: 'hidden',
    minWidth: '0',
    marginInlineStart: '6px',
    paddingBlock: '2px',
    paddingInline: '10px',
    borderRadius: '999px',
    fontSize: '12px',
    color: cssVar.colorText,
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    backgroundColor: cssVar.colorFillTertiary,
    backgroundImage: 'none',
  },
});

export const AskUserQuestionInspector = memo<
  BuiltinInspectorProps<AskUserQuestionArgs, AskUserQuestionResultState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading, pluginState, result }) => {
  const { t } = useTranslation('plugin');
  const label = t('builtins.lobe-user-interaction.apiName.askUserQuestion');
  const argsQuestions = normalizeAskUserQuestions(args);
  const questions = argsQuestions.length ? argsQuestions : normalizeAskUserQuestions(partialArgs);
  const firstQuestion = questions[0];
  const firstSummary = firstQuestion?.header || firstQuestion?.question;
  const answerSummary = summarizeAskUserAnswers(
    questions,
    resolveAskUserAnswers(pluginState, result?.content),
  );
  const questionSummary =
    questions.length > 1 && firstSummary
      ? `${firstSummary} +${questions.length - 1}`
      : firstSummary;
  const summary = answerSummary ?? questionSummary;

  if (isArgumentsStreaming && !summary) {
    return (
      <div className={inspectorTextStyles.root} data-testid="ask-user-question-inspector">
        <StatusShimmer text={<>{label}</>} />
      </div>
    );
  }

  return (
    <div className={inspectorTextStyles.root} data-testid="ask-user-question-inspector">
      <span>
        {isArgumentsStreaming || isLoading ? <StatusShimmer text={<>{label}</>} /> : <>{label}</>}
      </span>
      {summary && <span {...stylex.props(styles.chip)}>{summary}</span>}
    </div>
  );
});

AskUserQuestionInspector.displayName = 'AskUserQuestionInspector';

export default AskUserQuestionInspector;
