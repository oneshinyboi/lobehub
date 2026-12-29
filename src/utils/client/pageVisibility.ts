let desktopWindowHidden = false;

export const isPageVisible = (): boolean => {
  if (desktopWindowHidden) return false;
  if (typeof document === 'undefined') return true;
  return !document.hidden && document.visibilityState !== 'hidden';
};

// The main process reports the window's real state (visible = isVisible() && !isMinimized()),
// also on X11 where a covered window can still count as visible. A synthetic visibilitychange
// lets SWR and the hand-written pollers re-check isPageVisible().
export const setDesktopWindowHidden = (hidden: boolean) => {
  if (desktopWindowHidden === hidden) return;
  desktopWindowHidden = hidden;
  if (typeof document !== 'undefined') document.dispatchEvent(new Event('visibilitychange'));
};
