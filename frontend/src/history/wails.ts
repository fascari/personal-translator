import { Window } from "@wailsio/runtime";
import { HistoryService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { HistoryEntryDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import { known, languages, operations, tones } from "../translation/options";
import { ratingOptions } from "./api";
import type { HistoryApi, HistoryEntry } from "./api";

const narrowestWindow = 560;
const unreadable = "The history could not be read.";

function toEntry(dto: HistoryEntryDTO): HistoryEntry {
  return {
    ...dto,
    operation: known(operations, dto.operation, unreadable),
    tone: known(tones, dto.tone, unreadable),
    sourceLanguage:
      dto.sourceLanguage === ""
        ? undefined
        : known(languages, dto.sourceLanguage, unreadable),
    targetLanguage: known(languages, dto.targetLanguage, unreadable),
    rating: known(ratingOptions, dto.rating, unreadable),
  };
}

// Full screen skips a change, so the next one must know which width is in use.
let isWide = false;

export const wailsHistoryApi: HistoryApi = {
  async list({ search, before = 0 }) {
    const { entries, hasMore } = await HistoryService.List({ search, before });
    return { entries: (entries ?? []).map(toEntry), hasMore };
  },

  async rate(id, rating) {
    await HistoryService.Rate(id, rating);
  },

  async delete(id) {
    await HistoryService.Delete(id);
  },

  async clear() {
    await HistoryService.Clear();
  },

  onChange: onStateChange,

  async widenWindow(by) {
    const widens = by > 0;
    if (widens === isWide || (await Window.IsFullscreen())) {
      return;
    }
    isWide = widens;
    const { width, height } = await Window.Size();
    await Window.SetSize(Math.max(width + by, narrowestWindow), height);
  },
};
