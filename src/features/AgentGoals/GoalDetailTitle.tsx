import { GOAL_TITLE_MAX_LENGTH } from '@lobechat/const/goal';
import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { TextArea } from '@lobehub/ui';
import { memo, type Ref } from 'react';
import { useTranslation } from 'react-i18next';

import { usePermission } from '@/hooks/usePermission';
import { useResourceManageable } from '@/hooks/useResourceManageable';
import { goalSelectors, useGoalStore } from '@/store/goal';

import { useGoalRename } from './useGoalActions';
import { useGoalTitleEditor } from './useGoalTitleEditor';

/** Past this many lines the header scrolls the title instead of pushing the page down. */
const MAX_TITLE_ROWS = 3;

// The TextArea control puts 8px of padding above the textarea and the textarea
// itself sits flush in it; the composited shimmer overlay paints the same text
// box (22px / 600 / 1.5 line-height, max 3 lines) while the title is renamed.
const RENAMING_OVERLAY_STYLE = {
  position: 'absolute',
  insetBlockStart: 8,
  insetInline: 0,
  overflow: 'hidden',
  maxHeight: `calc(1.5em * ${MAX_TITLE_ROWS})`,
  pointerEvents: 'none',
  fontSize: 22,
  fontWeight: 600,
  lineHeight: 1.5,
} as const;

const TITLE_INPUT_STYLES = {
  input: {
    fontSize: 22,
    fontWeight: 600,
    lineHeight: 1.5,
    minHeight: 'auto',
  },
} as const;

const RENAMING_INPUT_STYLES = {
  input: {
    ...TITLE_INPUT_STYLES.input,
    // The composited StatusShimmer overlay paints the glyphs while the title
    // is being renamed; the textarea keeps its value, role and readOnly state.
    color: 'transparent',
    WebkitTextFillColor: 'transparent',
  },
} as const;

interface GoalDetailTitleProps {
  creatorUserId?: string | null;
  goalId: string;
  /** Lets the header's menu move focus here for its Rename entry. */
  inputRef?: Ref<HTMLTextAreaElement>;
  title: string;
}

/**
 * The goal page's title, edited in place (see `useGoalTitleEditor`). Wraps
 * instead of truncating, up to `MAX_TITLE_ROWS`, so a goal still titled with a
 * whole pasted prompt cannot take over the page before it is renamed.
 */
const GoalDetailTitle = memo<GoalDetailTitleProps>(({ creatorUserId, goalId, inputRef, title }) => {
  const { t } = useTranslation('common');
  const { allowed: canEdit } = usePermission('create_content');
  // Same rule the server applies to a workspace goal: its creator or an owner.
  const canManage = useResourceManageable(creatorUserId);
  const renaming = useGoalStore(goalSelectors.isGoalTitleRenaming(goalId));
  const { rename } = useGoalRename(goalId);
  const { onBlur, onKeyDown, setValue, value } = useGoalTitleEditor(title, rename);

  return (
    <h1 style={{ margin: 0 }}>
      <span style={{ display: 'block', position: 'relative' }}>
        <TextArea
          aria-label={t('rename')}
          autoSize={{ maxRows: MAX_TITLE_ROWS, minRows: 1 }}
          maxLength={GOAL_TITLE_MAX_LENGTH}
          readOnly={!canEdit || !canManage || renaming}
          ref={inputRef}
          style={{ padding: 0 }}
          styles={renaming ? RENAMING_INPUT_STYLES : TITLE_INPUT_STYLES}
          value={value}
          variant={'borderless'}
          onBlur={onBlur}
          onChange={(event) => setValue(event.target.value)}
          onKeyDown={onKeyDown}
        />
        {renaming && (
          <span aria-hidden style={RENAMING_OVERLAY_STYLE}>
            <StatusShimmer multiline text={value} />
          </span>
        )}
      </span>
    </h1>
  );
});

GoalDetailTitle.displayName = 'GoalDetailTitle';

export default GoalDetailTitle;
