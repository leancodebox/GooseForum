import { createContext, useContext, type Dispatch, type SetStateAction } from "react";
import type { TopicCategoryPayload } from "@gooseforum/client";

export interface ShellHeaderState {
  title: string;
  tags: TopicCategoryPayload[];
  visible: boolean;
}

export const emptyShellHeader: ShellHeaderState = {
  title: "",
  tags: [],
  visible: false,
};

export const ShellHeaderContext = createContext<
  Dispatch<SetStateAction<ShellHeaderState>>
>(() => undefined);

export function useShellHeader() {
  return useContext(ShellHeaderContext);
}
