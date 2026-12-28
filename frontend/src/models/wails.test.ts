import { beforeEach, describe, expect, it, vi } from "vitest";
import { wailsModelsApi } from "./wails";

const service = vi.hoisted(() => ({ List: vi.fn(), Choose: vi.fn() }));

vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ ModelsService: service }),
);

describe("wailsModelsApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("should list and choose the models of a provider in Go", async () => {
    const listed = {
      models: [{ id: "model-a", name: "Model A" }],
      selected: "model-a",
    };
    service.List.mockResolvedValue(listed);

    await expect(wailsModelsApi.list("ollama")).resolves.toEqual(listed);
    await wailsModelsApi.choose("ollama", "model-a");

    expect(service.List).toHaveBeenCalledExactlyOnceWith("ollama");
    expect(service.Choose).toHaveBeenCalledExactlyOnceWith("ollama", "model-a");
  });
});
