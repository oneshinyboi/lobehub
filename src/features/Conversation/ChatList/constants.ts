/** Class of the virtual list that renders a conversation's rows. */
export const VLIST_CLASS_NAME = 'conversation-vlist';

/**
 * Synthetic virtua rows around the message rows. One leading row holds the
 * header slot and the history skeleton; the footer row hosts the forward-list
 * skeleton/retry and footer slot. Keeping the leading row permanent matters
 * because virtua keys rows by index — inserting a row on load start would shift
 * every index and remount each message, dropping local UI state.
 */
export const CONVERSATION_HEADER_ID = '__conversation_header__';
export const CONVERSATION_FOOTER_ID = '__conversation_footer__';
export const LEADING_ROWS = 1;

/**
 * Class of the print-only transcript mounted on `document.body` while the
 * browser prints. Global print styles hide every other body child when it is
 * present, so the paper carries the messages without the app chrome.
 */
export const CONVERSATION_PRINT_ROOT_CLASS = 'conversation-print-root';
