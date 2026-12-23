export type TopicListMode = "waterfall" | "pagination";

const modeKey = "goose:topic-list-mode";

export function readMode(): TopicListMode {
  try {
    return localStorage.getItem(modeKey) === "pagination"
      ? "pagination"
      : "waterfall";
  } catch {
    return "waterfall";
  }
}

export function saveMode(mode: TopicListMode) {
  localStorage.setItem(modeKey, mode);
}
