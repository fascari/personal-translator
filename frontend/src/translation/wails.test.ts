import { beforeEach, describe, expect, it, vi } from "vitest";
import type { TranslationRequest } from "./api";
import { wailsTranslationApi } from "./wails";

type Listener = (event: { data: unknown }) => void;

const service = vi.hoisted(() => ({ Translate: vi.fn() }));
const events = vi.hoisted(() => ({ On: vi.fn() }));
const clipboard = vi.hoisted(() => ({ SetText: vi.fn() }));

vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ TranslationsService: service }),
);
vi.mock("@wailsio/runtime", () => ({
  Events: events,
  Clipboard: clipboard,
}));

const request: TranslationRequest = {
  operation: "translate",
  tone: "casual",
  sourceLanguage: "pt-BR",
  targetLanguage: "en-US",
  profileId: "PROFILE001",
  text: "Oi",
};

const result = { text: "Hey there", provider: "ChatGPT", model: "Model A" };

function call(outcome: Promise<unknown>) {
  const cancelOn = vi.fn(() => outcome);
  return { cancelOn };
}

describe("wailsTranslationApi", () => {
  const { signal } = new AbortController();
  const off = vi.fn();
  let emit: Listener;

  beforeEach(() => {
    vi.resetAllMocks();
    events.On.mockImplementation((_name: string, listener: Listener) => {
      emit = listener;
      return off;
    });
  });

  it("should say when the history could not keep the result", async () => {
    service.Translate.mockReturnValue(
      call(Promise.resolve({ ...result, historyFailed: true })),
    );

    await expect(
      wailsTranslationApi.translate(request, vi.fn(), signal),
    ).resolves.toEqual({ ...result, historyFailed: true });
  });

  it.each([
    { saved: 7, historyId: 7 },
    { saved: undefined, historyId: 0 },
  ])(
    "should send a refinement of entry $historyId and answer with the new one",
    async ({ saved, historyId }) => {
      service.Translate.mockReturnValue(
        call(Promise.resolve({ ...result, historyId: 8 })),
      );
      const change = { previous: "Hey", instruction: "shorter" };

      await expect(
        wailsTranslationApi.translate(
          {
            ...request,
            refinement: {
              ...change,
              ...(saved !== undefined && { historyId: saved }),
            },
          },
          vi.fn(),
          signal,
        ),
      ).resolves.toEqual({ ...result, historyId: 8 });

      expect(service.Translate).toHaveBeenCalledExactlyOnceWith({
        ...request,
        id: expect.any(String) as string,
        refinement: { ...change, historyId },
      });
    },
  );

  it("should not take a result that was not saved for an entry", async () => {
    service.Translate.mockReturnValue(
      call(Promise.resolve({ ...result, historyId: 0 })),
    );

    const got = await wailsTranslationApi.translate(request, vi.fn(), signal);

    expect(got).not.toHaveProperty("historyId");
  });

  it("should pass on only the pieces of its own request", async () => {
    service.Translate.mockImplementation((sent: { id: string }) => {
      const piece = { provider: "ChatGPT", model: "Model A" };
      emit({ data: { ...piece, requestId: "another", text: "no" } });
      emit({ data: { ...piece, requestId: sent.id, text: "Hey" } });
      emit({ data: { ...piece, requestId: sent.id, text: "Oh", attempt: 2 } });
      emit({ data: null });
      return call(Promise.resolve(result));
    });
    const onDelta = vi.fn();

    await expect(wailsTranslationApi.translate(request, onDelta, signal)).resolves.toEqual(
      result,
    );

    expect(events.On).toHaveBeenCalledExactlyOnceWith(
      "translation:delta",
      expect.any(Function),
    );
    expect(service.Translate).toHaveBeenCalledExactlyOnceWith({
      ...request,
      id: expect.any(String) as string,
    });
    const shown = { provider: "ChatGPT", model: "Model A" };
    expect(onDelta.mock.calls).toEqual([
      [{ ...shown, text: "Hey", attempt: 0 }],
      [{ ...shown, text: "Oh", attempt: 2 }],
    ]);
    expect(off).toHaveBeenCalledOnce();
  });

  it("should use a new id for each request", async () => {
    service.Translate.mockImplementation(() => call(Promise.resolve(result)));

    await wailsTranslationApi.translate(request, vi.fn(), signal);
    await wailsTranslationApi.translate(request, vi.fn(), signal);

    const ids = service.Translate.mock.calls.map(
      ([sent]) => (sent as { id: string }).id,
    );
    expect(new Set(ids).size).toBe(2);
  });

  it("should stop listening and pass on the reason of a failure", async () => {
    service.Translate.mockImplementation(() =>
      call(Promise.reject(new Error("The connection dropped."))),
    );

    await expect(
      wailsTranslationApi.translate(request, vi.fn(), signal),
    ).rejects.toThrow("The connection dropped.");

    expect(off).toHaveBeenCalledOnce();
  });

  it.each([
    { sent: "usage_limit", kind: "usage_limit" },
    { sent: "sign_in_required", kind: "sign_in_required" },
    { sent: "not_enabled", kind: "not_enabled" },
    { sent: "not_allowed", kind: "not_allowed" },
    { sent: "not_running", kind: "not_running" },
    { sent: "no_model", kind: "no_model" },
    { sent: "local_only", kind: "local_only" },
    { sent: "something_new", kind: "other" },
  ])("should reject a $sent failure as $kind", async ({ sent, kind }) => {
    service.Translate.mockReturnValue(
      call(
        Promise.resolve({
          text: "",
          provider: "",
          model: "",
          cancelled: false,
          failure: { kind: sent, message: "It failed." },
        }),
      ),
    );

    await expect(
      wailsTranslationApi.translate(request, vi.fn(), signal),
    ).rejects.toMatchObject({ kind, message: "It failed." });
    expect(off).toHaveBeenCalledOnce();
  });

  it("should pass on which providers could not answer", async () => {
    const otherFailures = [
      { provider: "ChatGPT", model: "", message: "The limit was reached." },
    ];
    service.Translate.mockReturnValueOnce(
      call(Promise.resolve({ ...result, otherFailures })),
    ).mockReturnValueOnce(
      call(
        Promise.resolve({
          otherFailures,
          failure: { kind: "not_running", message: "It failed." },
        }),
      ),
    );

    await expect(
      wailsTranslationApi.translate(request, vi.fn(), signal),
    ).resolves.toEqual({ ...result, otherFailures });
    await expect(
      wailsTranslationApi.translate(request, vi.fn(), signal),
    ).rejects.toMatchObject({ kind: "not_running", otherFailures });
  });

  it("should tie the call to the signal that cancels it", async () => {
    const running = call(Promise.resolve(result));
    service.Translate.mockReturnValue(running);

    await wailsTranslationApi.translate(request, vi.fn(), signal);

    expect(running.cancelOn).toHaveBeenCalledExactlyOnceWith(signal);
  });

  it("should copy to the clipboard of the system", async () => {
    clipboard.SetText.mockResolvedValue(undefined);

    await wailsTranslationApi.copy("Hey there");

    expect(clipboard.SetText).toHaveBeenCalledExactlyOnceWith("Hey there");
  });
});
