import { Button } from "react-aria-components";
import { SettingSwitch } from "../SettingSwitch";
import { secondaryButton } from "../translation/buttonStyles";
import type { SettingsApi } from "./api";
import { useOpenAtLogin } from "./useOpenAtLogin";

interface Props {
  api: SettingsApi;
}

export function LoginSettings({ api }: Props) {
  const { state, failure, save } = useOpenAtLogin(api);

  return (
    <div className="flex flex-col gap-3">
      <SettingSwitch
        label="Open at login"
        isSelected={state === "on"}
        onChange={(isOn) => void save(isOn)}
      />
      <p className="text-xs text-content-muted">
        Only the menu bar icon appears when you log in to this Mac.
      </p>
      {state === "blocked" && (
        <div role="status" className="flex flex-col items-start gap-2 text-sm">
          <p>
            macOS is blocking this. Turn on Personal Translator in System
            Settings &gt; General &gt; Login Items &amp; Extensions.
          </p>
          <Button
            onPress={() => void api.showLoginItems()}
            className={secondaryButton}
          >
            Open System Settings
          </Button>
        </div>
      )}
      {failure !== null && (
        <p role="alert" className="text-sm">
          {failure}
        </p>
      )}
    </div>
  );
}
