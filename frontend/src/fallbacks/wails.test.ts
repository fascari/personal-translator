import { beforeEach, describe, expect, it, vi } from "vitest";
import { wailsFallbacksApi } from "./wails";

const service = vi.hoisted(() => ({ List: vi.fn(), Save: vi.fn() }));

vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ FallbacksService: service }),
);

describe("wailsFallbacksApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("should list and save the fallbacks in Go", async () => {
    const listed = [{ provider: "ollama", model: "model-a" }];
    service.List.mockResolvedValue(listed);

    await expect(wailsFallbacksApi.list()).resolves.toEqual(listed);
    await wailsFallbacksApi.save(listed);

    expect(service.Save).toHaveBeenCalledExactlyOnceWith(listed);
  });

  it("should take no list for an empty one", async () => {
    service.List.mockResolvedValue(null);

    await expect(wailsFallbacksApi.list()).resolves.toEqual([]);
  });
});
