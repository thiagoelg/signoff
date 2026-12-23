import type { Draft } from "~/api";
import type { CommentableLines } from "~/diff";

export interface PlacedDraft {
  draft: Draft;
  /** Where the comment belongs now. It differs from the draft after new pushes. */
  line: number;
  startLine: number;
  /** True when the commented code is gone, so only the file is left to comment on. */
  lost: boolean;
}

/** Finds the line of a draft again after the code around it changed. */
export function placeDraft(draft: Draft, lines: CommentableLines): PlacedDraft {
  const same = { draft, line: draft.line, startLine: draft.startLine, lost: false };
  if (draft.fileLevel) {
    return { ...same, lost: !lines.hasFile(draft.path) };
  }
  const now = lines.textOf(draft.path, draft.side, draft.line);
  if (now !== undefined && (now === draft.anchor || !draft.anchor)) {
    return same;
  }
  const moved = lines.findText(draft.path, draft.side, draft.anchor, draft.line);
  if (moved === undefined) {
    return { ...same, lost: true };
  }
  const startLine = draft.startLine > 0 ? draft.startLine + moved - draft.line : 0;
  const sameHunk =
    lines.hunkOf(draft.path, draft.startSide || draft.side, startLine) ===
    lines.hunkOf(draft.path, draft.side, moved);
  return { draft, line: moved, startLine: sameHunk ? startLine : 0, lost: false };
}

/** Turns drafts into what GitHub accepts. A lost draft becomes a comment on the file that quotes the code. */
export function draftToSend(p: PlacedDraft): Draft {
  if (!p.lost || p.draft.fileLevel) {
    return { ...p.draft, line: p.line, startLine: p.startLine };
  }
  const quote = p.draft.anchor.trim() ? `> \`${p.draft.anchor.trim()}\`\n\n` : "";
  return { ...p.draft, fileLevel: true, body: quote + p.draft.body };
}

export interface Suggestion {
  text: string;
  /** The code inside of the block. */
  code: string;
}

export function suggestion(code: string): Suggestion {
  // The code itself may contain a fence.
  const longest = Math.max(2, ...Array.from(code.matchAll(/`{3,}/g), (m) => m[0].length));
  const fence = "`".repeat(longest + 1);
  return { code, text: `${fence}suggestion\n${code}\n${fence}\n` };
}

const FENCE = /^(`{3,})([^`\n]*)\n([\s\S]*?)\n?^\1`*[ \t]*$\n?/gm;

/** Splits Markdown into text and fenced code. Only code has a language, which may be empty. */
export function splitFences(text: string): { text: string; language?: string }[] {
  const parts: { text: string; language?: string }[] = [];
  let end = 0;
  for (const m of text.matchAll(FENCE)) {
    if (text.slice(end, m.index).trim()) {
      parts.push({ text: text.slice(end, m.index).trim() });
    }
    parts.push({ text: m[3], language: m[2].trim() });
    end = m.index + m[0].length;
  }
  if (text.slice(end).trim()) {
    parts.push({ text: text.slice(end).trim() });
  }
  return parts;
}
