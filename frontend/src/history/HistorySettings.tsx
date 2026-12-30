import { useState } from "react";
import {
  Button,
  Dialog,
  Heading,
  Modal,
  ModalOverlay,
} from "react-aria-components";
import { errorMessage } from "../errorMessage";
import { OptionSelect } from "../OptionSelect";
import { SettingSwitch } from "../SettingSwitch";
import { retentions } from "../settings/api";
import type { Settings } from "../settings/api";
import type { SettingsState } from "../settings/useSettings";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";
import type { HistoryApi } from "./api";

interface Props {
  api: HistoryApi;
  settings: Settings;
  saveHistory: SettingsState["saveHistory"];
  saveRetention: SettingsState["saveHistoryRetention"];
}

export function HistorySettings({
  api,
  settings,
  saveHistory,
  saveRetention,
}: Props) {
  const [isTurningOff, setIsTurningOff] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const attempt = async (action: () => Promise<void>) => {
    try {
      await action();
      setFailure(null);
    } catch (error) {
      setFailure(errorMessage(error, "This could not be saved. Try again."));
    }
  };
  const turnOff = (deletesEntries: boolean) => {
    setIsTurningOff(false);
    void attempt(async () => {
      // Off first, or a result that ends in between would be saved again.
      await saveHistory(false);
      if (deletesEntries) {
        await api.clear();
      }
    });
  };

  return (
    <div className="flex flex-col gap-3">
      <SettingSwitch
        label="Save history"
        isSelected={settings.history === "on"}
        onChange={(isOn) => {
          if (isOn) {
            void attempt(() => saveHistory(true));
          } else {
            setIsTurningOff(true);
          }
        }}
      />
      <p className="text-xs text-content-muted">
        Your texts and their results stay on this Mac.
      </p>
      <OptionSelect
        label="Keep entries for"
        showsLabel
        options={retentions}
        value={settings.historyRetention}
        onChange={(retention) => void attempt(() => saveRetention(retention))}
      />
      <p className="text-xs text-content-muted">
        Older entries are deleted each time the app opens.
      </p>
      {failure !== null && (
        <p role="alert" className="text-sm">
          {failure}
        </p>
      )}
      <ModalOverlay
        isOpen={isTurningOff}
        onOpenChange={setIsTurningOff}
        className="fixed inset-0 z-20 flex items-center justify-center bg-content/30"
      >
        <Modal className="w-96 rounded-lg border border-border bg-surface p-5 shadow-xl">
          <Dialog
            role="alertdialog"
            className="flex flex-col gap-3 outline-none"
          >
            <Heading slot="title" className="text-base font-semibold">
              Delete what is already saved?
            </Heading>
            <p className="text-sm text-content-muted">
              New results will not be saved. You can't undo deleting the saved
              entries.
            </p>
            <div className="flex justify-end gap-2">
              <Button
                onPress={() => {
                  setIsTurningOff(false);
                }}
                className={secondaryButton}
              >
                Cancel
              </Button>
              <Button
                onPress={() => {
                  turnOff(true);
                }}
                className={secondaryButton}
              >
                Delete entries
              </Button>
              <Button
                onPress={() => {
                  turnOff(false);
                }}
                className={primaryButton}
              >
                Keep entries
              </Button>
            </div>
          </Dialog>
        </Modal>
      </ModalOverlay>
    </div>
  );
}
