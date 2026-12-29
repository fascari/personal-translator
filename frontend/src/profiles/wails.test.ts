import { beforeEach, describe, expect, it, vi } from "vitest";
import { anaVoice } from "../fakeApis";
import { wailsProfilesApi } from "./wails";

const service = vi.hoisted(() => ({
  List: vi.fn(),
  Choose: vi.fn(),
  Create: vi.fn(),
  Duplicate: vi.fn(),
  Save: vi.fn(),
  AddExample: vi.fn(),
  Delete: vi.fn(),
  Import: vi.fn(),
  Export: vi.fn(),
}));

vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ ProfilesService: service }),
);
vi.mock("@wailsio/runtime", () => ({ Events: { On: vi.fn() } }));

describe("wailsProfilesApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("should list the profiles of Go, with lists that are never null", async () => {
    service.List.mockResolvedValue({
      profiles: [{ ...anaVoice, terms: null, examples: null }],
      selected: anaVoice.id,
    });

    await expect(wailsProfilesApi.list()).resolves.toEqual({
      profiles: [{ ...anaVoice, terms: [], examples: [] }],
      selected: anaVoice.id,
    });
  });

  it("should refuse a value it does not know", async () => {
    service.List.mockResolvedValue({
      profiles: [{ ...anaVoice, defaultTone: "angry" }],
      selected: anaVoice.id,
    });

    await expect(wailsProfilesApi.list()).rejects.toThrow(
      "The profiles could not be read.",
    );
  });

  it("should add an example, with the position it replaces", async () => {
    const [example] = anaVoice.examples;
    if (!example) {
      throw new Error("the voice has no example");
    }
    service.AddExample.mockResolvedValue({ ...anaVoice, terms: null });

    await expect(
      wailsProfilesApi.addExample("A", example, 4),
    ).resolves.toEqual({ ...anaVoice, terms: [] });

    expect(service.AddExample).toHaveBeenCalledExactlyOnceWith("A", example, 4);
  });

  it("should pass each action on to its own method", async () => {
    service.Duplicate.mockResolvedValue(anaVoice);
    service.Import.mockResolvedValue(null);

    await wailsProfilesApi.choose("A");
    await wailsProfilesApi.duplicate("B");
    await wailsProfilesApi.delete("C");
    await wailsProfilesApi.exportFile("D");
    await wailsProfilesApi.save(anaVoice);

    await expect(wailsProfilesApi.importFile()).resolves.toBeNull();
    expect(service.Choose).toHaveBeenCalledExactlyOnceWith("A");
    expect(service.Duplicate).toHaveBeenCalledExactlyOnceWith("B");
    expect(service.Delete).toHaveBeenCalledExactlyOnceWith("C");
    expect(service.Export).toHaveBeenCalledExactlyOnceWith("D");
    expect(service.Save).toHaveBeenCalledExactlyOnceWith(anaVoice);
  });
});
