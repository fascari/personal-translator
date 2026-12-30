import { beforeEach, describe, expect, it, vi } from "vitest";
import { wailsUpdatesApi } from "./wails";

const service = vi.hoisted(() => ({
  State: vi.fn(),
  Install: vi.fn(),
  Dismiss: vi.fn(),
}));
const runtime = vi.hoisted(() => ({
  Browser: { OpenURL: vi.fn() },
  Events: { On: vi.fn() },
}));

vi.mock("@wailsio/runtime", () => runtime);
vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ UpdatesService: service }),
);

describe("wailsUpdatesApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it.each([
    {
      dto: { status: "available", version: "0.2.0", message: "" },
      expected: { status: "available", version: "0.2.0" },
    },
    {
      dto: { status: "check_failed", version: "", message: "Offline." },
      expected: { status: "check_failed", message: "Offline." },
    },
    {
      dto: { status: "install_failed", version: "0.2.0", message: "Refused." },
      expected: {
        status: "install_failed",
        version: "0.2.0",
        message: "Refused.",
      },
    },
    {
      dto: { status: "idle", version: "", message: "" },
      expected: { status: "idle" },
    },
  ])("should read $dto.status from Go", async ({ dto, expected }) => {
    service.State.mockResolvedValue(dto);

    await expect(wailsUpdatesApi.state()).resolves.toEqual(expected);
  });

  it("should install and dismiss in Go", async () => {
    await wailsUpdatesApi.install();
    expect(service.Install).toHaveBeenCalledOnce();
    expect(service.Dismiss).not.toHaveBeenCalled();

    await wailsUpdatesApi.dismiss();
    expect(service.Dismiss).toHaveBeenCalledOnce();
  });

  it("should open the latest release in the browser", async () => {
    await wailsUpdatesApi.openDownloadPage();

    expect(runtime.Browser.OpenURL).toHaveBeenCalledExactlyOnceWith(
      "https://github.com/fascari/personal-translator/releases/latest",
    );
  });

  it("should listen to its own event", () => {
    const listener = vi.fn();

    wailsUpdatesApi.onChange(listener);

    expect(runtime.Events.On).toHaveBeenCalledExactlyOnceWith(
      "update:changed",
      listener,
    );
  });
});
