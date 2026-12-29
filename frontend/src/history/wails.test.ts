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
  ResizeForSidebar: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({ Events: { On: vi.fn() } }));
vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ HistoryService: service, WindowService: appWindow }),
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

  it("should make room for the sidebar in Go", async () => {
    await wailsHistoryApi.setSidebarWidth(280);

    expect(appWindow.ResizeForSidebar).toHaveBeenCalledExactlyOnceWith(280);
  });
});
