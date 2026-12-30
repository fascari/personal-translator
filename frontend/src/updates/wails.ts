import { Browser, Events } from "@wailsio/runtime";
import { UpdatesService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { UpdateDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { Update, UpdatesApi } from "./api";

const changedEvent = "update:changed";
const downloadPage =
  "https://github.com/fascari/personal-translator/releases/latest";

function toUpdate({ status, version, message }: UpdateDTO): Update {
  switch (status) {
    case "checking":
      return { status };
    case "current":
    case "available":
    case "installing":
      return { status, version };
    case "check_failed":
      return { status, message };
    case "install_failed":
      return { status, version, message };
    default:
      return { status: "idle" };
  }
}

export const wailsUpdatesApi: UpdatesApi = {
  async state() {
    return toUpdate(await UpdatesService.State());
  },

  async install() {
    await UpdatesService.Install();
  },

  async dismiss() {
    await UpdatesService.Dismiss();
  },

  async openDownloadPage() {
    await Browser.OpenURL(downloadPage);
  },

  onChange(listener) {
    return Events.On(changedEvent, listener);
  },
};
