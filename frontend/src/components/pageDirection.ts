export function pageDirection(event: Pick<KeyboardEvent,
  'key' | 'defaultPrevented' | 'isComposing' | 'repeat' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey'>) {
  if (event.defaultPrevented || event.isComposing || event.repeat ||
      event.ctrlKey || event.altKey || event.shiftKey || event.metaKey) {
    return;
  }

  switch (event.key) {
    case 'ArrowLeft':
      return 'previous';
    case 'ArrowRight':
      return 'next';
  }
}
