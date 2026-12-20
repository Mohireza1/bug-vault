/**
 * Lightweight, XSS-safe inline markdown formatter for bug entry titles.
 * Supports **bold**, *italic*, ~~strike~~, and `code`.
 */
export function escapeHtml(raw: string): string {
  return raw
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

/** Convert inline markdown in a bug title to safe HTML spans using theme tokens. */
export function renderInlineMarkdown(raw: string): string {
  let s = escapeHtml(raw);
  // Protect inline code spans first so markers inside backticks stay literal.
  const codes: string[] = [];
  s = s.replace(/`([^`]+)`/g, (_m, code: string) => {
    const idx = codes.length;
    codes.push(
      `<code class="rounded border border-border bg-surface px-1 py-0.5 font-mono text-[0.9em] text-code">${code}</code>`,
    );
    return `@@BVCODE_${idx}@@`;
  });

  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong class="font-bold text-bold">$1</strong>');
  s = s.replace(/~~([^~]+)~~/g, '<s class="text-subtle line-through">$1</s>');
  s = s.replace(/(^|[^*])\*([^*]+)\*(?!\*)/g, '$1<em class="italic text-italic">$2</em>');

  return s.replace(/@@BVCODE_(\d+)@@/g, (_m, idx: string) => codes[Number(idx)] ?? "");
}

/** Wrap the selected range in an input with marker (e.g. `**` or `` ` ``). */
export function wrapInputSelection(
  input: HTMLInputElement | HTMLTextAreaElement,
  marker: string,
): { value: string; start: number; end: number } {
  const start = input.selectionStart ?? input.value.length;
  const end = input.selectionEnd ?? input.value.length;
  const selected = input.value.slice(start, end);
  const nextValue =
    input.value.slice(0, start) + marker + selected + marker + input.value.slice(end);
  return {
    value: nextValue,
    start: start + marker.length,
    end: end + marker.length,
  };
}
