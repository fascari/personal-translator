import { Events } from "@wailsio/runtime";

const changedEvent = "state:changed";

/** Runs the listener when Go saved a change made in any window. */
export function onStateChange(listener: () => void): () => void {
  return Events.On(changedEvent, listener);
}
