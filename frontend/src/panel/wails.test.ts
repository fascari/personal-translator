import { beforeEach, describe, expect, it, vi } from "vitest";
import type { PanelContent } from "./api";
import { wailsPanelApi } from "./wails";

const service = vi.hoisted(() => ({
  Resize: vi.fn(),
  Hide: vi.fn(),
  OpenInMain: vi.fn(),
}));
const events = vi.hoisted(() => ({ On: vi.fn() }));

vi.mock("@wailsio/runtime", () => ({ Events: events, Clipboard: {} }));
vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ QuickPanelService: service, TranslationsService: {} }),
);

const draft: PanelContent["draft"] = {
  operation: "explain",
  tone: "formal",
  sourceLanguage: undefined,
  targetLanguage: "en-US",
  source: "xyz",
};

const contents: { name: string; content: PanelContent }[] = [
  { name: "a text of an unknown language", content: { draft } },
  {
    name: "a result that is not in the history",
    content: {
      draft,
      result: {
        request: {
          operation: "translate",
          text: "xy",
          sourceLanguage: "pt-BR",
          targetLanguage: "en-US",
        },
        translation: { text: "A word", provider: "Ollama", model: "B" },
      },
    },
  },
  {
    name: "a saved result that came from a fallback",
    content: {
      draft,
      result: {
        request: {
          operation: "explain",
          text: "xy",
          sourceLanguage: undefined,
          targetLanguage: "en-US",
        },
        translation: {
          text: "A word",
          provider: "Ollama",
          model: "B",
          historyId: 7,
          otherFailures: [
            { provider: "ChatGPT", model: "A", message: "It is down." },
          ],
        },
      },
    },
  },
];

describe("wailsPanelApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it.each(contents)("should carry $name to the main window", async ({ content }) => {
    const listener = vi.fn();
    wailsPanelApi.onContent(listener);
    service.OpenInMain.mockImplementation((data: unknown) => {
      const [name, receive] = events.On.mock.calls[0] as [
        string,
        (event: { data: unknown }) => void,
      ];
      expect(name).toBe("panel:content");
      receive({ data });
    });

    await wailsPanelApi.openInMain(content);

    expect(listener).toHaveBeenCalledExactlyOnceWith(content);
  });

  it("should resize, hide and open the main window in Go", async () => {
    await wailsPanelApi.resize(320);
    await wailsPanelApi.hide();
    await wailsPanelApi.openInMain(null);

    expect(service.Resize).toHaveBeenCalledExactlyOnceWith(320);
    expect(service.Hide).toHaveBeenCalledOnce();
    expect(service.OpenInMain).toHaveBeenCalledExactlyOnceWith(null);
  });
});
