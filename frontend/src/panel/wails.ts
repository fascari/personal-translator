import { Events } from "@wailsio/runtime";
import { QuickPanelService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { PanelContentDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { known, languages, operations, tones } from "../translation/options";
import type { Language } from "../translation/options";
import { toFinished } from "../translation/wails";
import type { PanelApi, PanelContent } from "./api";

const contentEvent = "panel:content";
const unreadable = "The content of the quick panel could not be read.";

function toLanguage(value: string): Language | undefined {
  return value === "" ? undefined : known(languages, value, unreadable);
}

function toContent(dto: PanelContentDTO): PanelContent {
  return {
    draft: {
      operation: known(operations, dto.operation, unreadable),
      tone: known(tones, dto.tone, unreadable),
      sourceLanguage: toLanguage(dto.sourceLanguage),
      targetLanguage: known(languages, dto.targetLanguage, unreadable),
      source: dto.text,
    },
    ...(dto.result && {
      result: {
        request: {
          operation: known(operations, dto.result.operation, unreadable),
          text: dto.result.sourceText,
          sourceLanguage: toLanguage(dto.result.sourceLanguage),
          targetLanguage: known(
            languages,
            dto.result.targetLanguage,
            unreadable,
          ),
        },
        translation: toFinished(dto.result.translation),
      },
    }),
  };
}

function toDTO({ draft, result }: PanelContent): PanelContentDTO {
  return {
    operation: draft.operation,
    tone: draft.tone,
    sourceLanguage: draft.sourceLanguage ?? "",
    targetLanguage: draft.targetLanguage,
    text: draft.source,
    ...(result && {
      result: {
        operation: result.request.operation,
        sourceText: result.request.text,
        sourceLanguage: result.request.sourceLanguage ?? "",
        targetLanguage: result.request.targetLanguage,
        translation: {
          ...result.translation,
          historyId: result.translation.historyId ?? 0,
          historyFailed: result.translation.historyFailed ?? false,
          otherFailures: result.translation.otherFailures ?? [],
          cancelled: false,
        },
      },
    }),
  };
}

export const wailsPanelApi: PanelApi = {
  async resize(height) {
    await QuickPanelService.Resize(height);
  },

  async hide() {
    await QuickPanelService.Hide();
  },

  async openInMain(content) {
    await QuickPanelService.OpenInMain(content && toDTO(content));
  },

  onContent(listener) {
    return Events.On(contentEvent, (event) => {
      listener(toContent(event.data as PanelContentDTO));
    });
  },
};
