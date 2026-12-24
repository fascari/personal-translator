import { beforeEach, describe, expect, it, vi } from "vitest";
import { wailsTranslationApi } from "./wails";

type Listener = (event: { data: unknown }) => void;

const service = vi.hoisted(() => ({ Translate: vi.fn() }));
const events = vi.hoisted(() => ({ On: vi.fn() }));

vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ TranslationsService: service }),
);
vi.mock("@wailsio/runtime", () => ({ Events: events }));

const result = { text: "Hey there", provider: "ChatGPT", model: "Model A" };

describe("wailsTranslationApi", () => {
  const off = vi.fn();
  let emit: Listener;

  beforeEach(() => {
    vi.resetAllMocks();
    events.On.mockImplementation((_name: string, listener: Listener) => {
      emit = listener;
      return off;
    });
  });

  it("should pass on only the pieces of its own request", async () => {
    service.Translate.mockImplementation((request: { id: string }) => {
      const piece = { provider: "ChatGPT", model: "Model A" };
      emit({ data: { ...piece, requestId: "another", text: "no" } });
      emit({ data: { ...piece, requestId: request.id, text: "Hey" } });
      emit({ data: null });
      return Promise.resolve(result);
    });
    const onDelta = vi.fn();

    await expect(wailsTranslationApi.translate("Oi", onDelta)).resolves.toEqual(
      result,
    );

    expect(events.On).toHaveBeenCalledExactlyOnceWith(
      "translation:delta",
      expect.any(Function),
    );
    expect(service.Translate).toHaveBeenCalledExactlyOnceWith({
      id: expect.any(String) as string,
      text: "Oi",
    });
    expect(onDelta).toHaveBeenCalledExactlyOnceWith({
      text: "Hey",
      provider: "ChatGPT",
      model: "Model A",
    });
    expect(off).toHaveBeenCalledOnce();
  });

  it("should use a new id for each request", async () => {
    service.Translate.mockResolvedValue(result);

    await wailsTranslationApi.translate("Oi", vi.fn());
    await wailsTranslationApi.translate("Oi", vi.fn());

    const ids = service.Translate.mock.calls.map(
      ([request]) => (request as { id: string }).id,
    );
    expect(new Set(ids).size).toBe(2);
  });

  it("should stop listening and pass on the reason of a failure", async () => {
    service.Translate.mockRejectedValue(new Error("The connection dropped."));

    await expect(
      wailsTranslationApi.translate("Oi", vi.fn()),
    ).rejects.toThrow("The connection dropped.");

    expect(off).toHaveBeenCalledOnce();
  });
});
