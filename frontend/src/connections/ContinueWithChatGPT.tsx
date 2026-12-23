import { Button } from "react-aria-components";
import { ChatGPTLogo } from "./ChatGPTLogo";

export function ContinueWithChatGPT({ onPress }: { onPress: () => void }) {
  return (
    <Button
      onPress={onPress}
      className="flex w-full items-center justify-center gap-2 rounded-md bg-content px-4 py-2 text-sm font-medium text-surface outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-90 data-[pressed]:opacity-80"
    >
      <ChatGPTLogo on="content" />
      Continue with ChatGPT
    </Button>
  );
}
