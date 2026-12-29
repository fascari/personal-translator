import {
  HistoryService,
  WindowService,
} from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { HistoryEntryDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import { known, languages, operations, tones } from "../translation/options";
import { ratingOptions } from "./api";
import type { HistoryApi, HistoryEntry } from "./api";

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

  async setSidebarWidth(width) {
    await WindowService.ResizeForSidebar(width);
  },
};
