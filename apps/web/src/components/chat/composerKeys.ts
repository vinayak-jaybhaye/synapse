// Safari may end composition immediately before dispatching the confirmation key.
export function isComposing(event: Pick<KeyboardEvent, "isComposing" | "keyCode">) {
  return event.isComposing || event.keyCode === 229;
}

export function mentionKey(
  event: Pick<KeyboardEvent, "key" | "shiftKey" | "isComposing" | "keyCode">,
  hasResults: boolean,
) {
  if (isComposing(event)) return;
  if (event.key === "Escape") return "close";
  if (event.shiftKey || !hasResults) return;
  switch (event.key) {
    case "ArrowDown":
      return "next";
    case "ArrowUp":
      return "previous";
    case "Enter":
    case "Tab":
      return "select";
  }
}
