import type { Option } from "../OptionSelect";
import type { Draft } from "../translation/api";

/** Empty when the user did not rate the result. */
export type Rating = "" | "liked" | "disliked";

export const ratingOptions: readonly Option<Rating>[] = [
  { id: "", name: "Not rated" },
  { id: "liked", name: "Good result" },
  { id: "disliked", name: "Bad result" },
];

export interface HistoryEntry extends Draft {
  id: number;
  result: string;
  provider: string;
  model: string;
  /** An ISO 8601 date and time. */
  createdAt: string;
  /** The name of the voice that was used, which may no longer exist. */
  profile: string;
  rating: Rating;
}

export interface HistoryPage {
  entries: HistoryEntry[];
  hasMore: boolean;
}

export interface HistoryQuery {
  search: string;
  /** Lists only what is older than this entry. */
  before?: number;
}

export interface HistoryApi {
  /** Lists the newest entries first. */
  list(query: HistoryQuery): Promise<HistoryPage>;
  rate(id: number, rating: Rating): Promise<void>;
  delete(id: number): Promise<void>;
  clear(): Promise<void>;
  onChange(listener: () => void): () => void;
  /** Makes room for a sidebar of this width, or takes it back with 0. */
  setSidebarWidth(width: number): Promise<void>;
}
