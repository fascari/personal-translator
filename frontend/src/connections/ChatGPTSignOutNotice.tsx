import type { SignOutState } from "./useConnections";

export function ChatGPTSignOutNotice({ signOut }: { signOut: SignOutState }) {
  switch (signOut.kind) {
    case "unconfirmed":
      return (
        <p role="alert" className="text-sm text-content">
          You are signed out on this Mac, but ChatGPT did not confirm it. To
          make sure, disconnect Personal Translator in ChatGPT settings.
        </p>
      );
    case "failed":
      return (
        <p role="alert" className="text-sm text-content">
          {signOut.message}
        </p>
      );
    default:
      return null;
  }
}
