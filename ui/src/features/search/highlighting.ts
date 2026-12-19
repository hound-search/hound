export type HighlightSegment = { text: string; isMatch: boolean };

export type HighlightOptions = {
    query: string;
    literalSearch?: boolean;
    ignoreCase?: boolean;
};

/** Compile once per submitted search; null means render without highlights. */
export function compileHighlightPattern({
    query,
    literalSearch = false,
    ignoreCase = false,
}: HighlightOptions): RegExp | null {
    if (!query) return null;

    let source = query;
    let flags = ignoreCase ? "gi" : "g";
    if (literalSearch) {
        source = source.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    } else {
        // Match the leading Go flag conversion supported by legacy ToJSRegExp.
        const prefix = source.match(/^(?:\(\?[ims]+\))*/)?.[0] ?? "";
        flags += prefix.replace(/[^ims]/g, "");
        source = source.slice(prefix.length);
    }
    try {
        return new RegExp(source, [...new Set(flags)].join(""));
    } catch {
        return null;
    }
}

/** Preserve all source text; ignore empty matches and never mutate the caller's regex. */
export function segmentHighlights(
    text: string,
    pattern: RegExp | null
): HighlightSegment[] {
    if (!text) return [];
    if (!pattern) return [{ text, isMatch: false }];

    const matcher = new RegExp(
        pattern.source,
        pattern.flags.includes("g") ? pattern.flags : `${pattern.flags}g`
    );
    const segments: HighlightSegment[] = [];
    let cursor = 0;
    for (let match = matcher.exec(text); match; match = matcher.exec(text)) {
        if (!match[0].length) {
            // RegExp.exec does not advance empty matches. Respect Unicode code points.
            const codePoint = text.codePointAt(matcher.lastIndex);
            matcher.lastIndex +=
                (matcher.unicode || matcher.flags.includes("v")) &&
                codePoint !== undefined &&
                codePoint > 0xffff
                    ? 2
                    : 1;
            continue;
        }
        if (match.index > cursor)
            segments.push({
                text: text.slice(cursor, match.index),
                isMatch: false,
            });
        segments.push({ text: match[0], isMatch: true });
        cursor = match.index + match[0].length;
    }
    if (cursor < text.length)
        segments.push({ text: text.slice(cursor), isMatch: false });
    return segments;
}
