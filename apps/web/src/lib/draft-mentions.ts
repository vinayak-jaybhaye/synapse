// Textarea offsets are UTF-16 indices. Only a picker selection creates a mention.
export interface Mention {
  start: number;
  end: number;
  userId: string;
}

export function editMentions(
  previous: string,
  mentions: Mention[],
  text: string,
  cursor: number,
  inserted?: Mention,
): Mention[] {
  // Anchor the unchanged suffix at the caret so identical adjacent labels
  // retain the right identity when either one is removed.
  const delta = text.length - previous.length;
  let end = text.length;
  while (end > cursor && end > delta && previous[end - delta - 1] === text[end - 1]) end--;
  const oldEnd = end - delta;
  let start = 0;
  while (start < Math.min(inserted?.start ?? cursor, oldEnd) && previous[start] === text[start])
    start++;

  const result: Mention[] = [];
  for (const token of mentions) {
    if (token.end <= start) result.push(token);
    else if (token.start >= oldEnd) {
      result.push({ ...token, start: token.start + delta, end: token.end + delta });
    }
  }
  if (inserted) result.push(inserted);
  // Extending a label into another word turns it back into plain text.
  return result
    .filter(({ end }) => !/^[\p{L}\p{N}_-]/u.test(text.slice(end)))
    .sort((a, b) => a.start - b.start);
}

export function encodeMentions(text: string, mentions: Mention[]): string {
  let result = "";
  let offset = 0;
  for (const { start, end, userId } of mentions) {
    result += text.slice(offset, start) + `<@${userId}>`;
    offset = end;
  }
  return (result + text.slice(offset)).trim();
}
