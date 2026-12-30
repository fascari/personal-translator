// WebKit ends a composition before the Esc that closed it, so isComposing is
// already false there and only this key code tells the two apart.
const compositionKeyCode = 229;

export function isComposing(event: KeyboardEvent): boolean {
  // eslint-disable-next-line @typescript-eslint/no-deprecated
  return event.isComposing || event.keyCode === compositionKeyCode;
}
