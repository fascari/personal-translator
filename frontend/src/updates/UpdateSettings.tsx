import { useState } from "react";
import { errorMessage } from "../errorMessage";
import { SettingSwitch } from "../SettingSwitch";
import type { SettingsState } from "../settings/useSettings";

interface Props {
  isOn: boolean;
  onSave: SettingsState["saveUpdateChecks"];
}

export function UpdateSettings({ isOn, onSave }: Props) {
  const [failure, setFailure] = useState<string | null>(null);
  const save = async (next: boolean) => {
    try {
      await onSave(next);
      setFailure(null);
    } catch (error) {
      setFailure(errorMessage(error, "This could not be saved. Try again."));
    }
  };

  return (
    <div className="flex flex-col gap-3">
      <SettingSwitch
        label="Check for updates automatically"
        isSelected={isOn}
        onChange={(next) => void save(next)}
      />
      <p className="text-xs text-content-muted">
        The app asks GitHub for the latest version when it opens and once a day.
        It sends no text and no account.
      </p>
      {failure !== null && (
        <p role="alert" className="text-sm">
          {failure}
        </p>
      )}
    </div>
  );
}
