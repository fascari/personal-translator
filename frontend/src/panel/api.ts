import type { Draft, ShownResult } from "../translation/api";

/** What the main window needs to go on from where the panel is. */
export interface PanelContent {
  draft: Draft;
  result?: ShownResult;
}

export interface PanelApi {
  /** Asks for a window as high as the page, up to the bottom of the screen. */
  resize(height: number): Promise<void>;
  hide(): Promise<void>;
  /** Hides the panel. Null keeps what the main window already has. */
  openInMain(content: PanelContent | null): Promise<void>;
  onContent(listener: (content: PanelContent) => void): () => void;
}
