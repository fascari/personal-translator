import { beforeEach, describe, expect, it, vi } from "vitest";
import { savedEntry } from "../fakeApis";
import { wailsHistoryApi } from "./wails";

const service = vi.hoisted(() => ({
  List: vi.fn(),
  Rate: vi.fn(),
  Delete: vi.fn(),
  Clear: vi.fn(),
}));
const appWindow = vi.hoisted(() => ({
  IsFullscreen: vi.fn(),
  Size: vi.fn(),
  SetSize: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Events: { On: vi.fn() },
  Window: appWindow,
}));
vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ HistoryService: service }),
);

describe("wailsHistoryApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("should read entries, with or without a known language", async () => {
    service.List.mockResolvedValue({
      entries: [
        { ...savedEntry, rating: "liked" },
        { ...savedEntry, id: 2, sourceLanguage: "" },
      ],
      hasMore: true,
    });

    await expect(
      wailsHistoryApi.list({ search: "oi", before: 9 }),
    ).resolves.toEqual({
      entries: [
        { ...savedEntry, rating: "liked" },
        { ...savedEntry, id: 2, sourceLanguage: undefined },
      ],
      hasMore: true,
    });

    expect(service.List).toHaveBeenCalledExactlyOnceWith({
      search: "oi",
      before: 9,
    });
  });

  it("should refuse an entry it does not understand", async () => {
    service.List.mockResolvedValue({
      entries: [{ ...savedEntry, operation: "sing" }],
      hasMore: false,
    });

    await expect(wailsHistoryApi.list({ search: "" })).rejects.toThrow(
      "The history could not be read.",
    );
  });

  it("should rate and delete in Go", async () => {
    await wailsHistoryApi.rate(7, "disliked");
    await wailsHistoryApi.delete(7);
    await wailsHistoryApi.clear();

    expect(service.Rate).toHaveBeenCalledExactlyOnceWith(7, "disliked");
    expect(service.Delete).toHaveBeenCalledExactlyOnceWith(7);
    expect(service.Clear).toHaveBeenCalledOnce();
  });

  it("should widen once and take back only what it added", async () => {
    appWindow.IsFullscreen.mockResolvedValue(true);
    appWindow.Size.mockResolvedValue({ width: 700, height: 620 });
    await wailsHistoryApi.widenWindow(280);
    appWindow.IsFullscreen.mockResolvedValue(false);
    await wailsHistoryApi.widenWindow(-280);
    expect(appWindow.SetSize).not.toHaveBeenCalled();

    await wailsHistoryApi.widenWindow(280);
    expect(appWindow.SetSize).toHaveBeenLastCalledWith(980, 620);

    await wailsHistoryApi.widenWindow(-280);
    expect(appWindow.SetSize).toHaveBeenLastCalledWith(560, 620);
    expect(appWindow.SetSize).toHaveBeenCalledTimes(2);
  });
});
