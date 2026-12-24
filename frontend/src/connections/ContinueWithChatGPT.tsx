import type { Ref } from "react";
import { Button } from "react-aria-components";
import { ChatGPTLogo } from "./ChatGPTLogo";

interface Props {
  onPress: () => void;
  ref?: Ref<HTMLButtonElement> | undefined;
}

export function ContinueWithChatGPT({ onPress, ref }: Props) {
  return (
    <Button
      ref={ref}
      onPress={onPress}
      className="flex w-full items-center justify-center gap-2 rounded-md bg-content px-4 py-2 text-sm font-medium text-surface outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-90 data-[pressed]:opacity-80"
    >
      <ChatGPTLogo on="content" />
      Continue with ChatGPT
    </Button>
  );
}
