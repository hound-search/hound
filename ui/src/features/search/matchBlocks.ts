import type { LineMatch } from "../../gen/hound_pb";
import type { CodeLineData } from "./components/CodeLine";

/** Merge overlapping context ranges in source order without changing RPC data. */
export function coalesceMatches(
    matches: readonly LineMatch[]
): CodeLineData[][] {
    const ranges = matches
        .map((match) => ({
            start: match.lineNumber - match.before.length,
            lines: [
                ...match.before.map((content, index) => ({
                    number: match.lineNumber - match.before.length + index,
                    content,
                    isMatch: false,
                })),
                {
                    number: match.lineNumber,
                    content: match.line,
                    isMatch: true,
                },
                ...match.after.map((content, index) => ({
                    number: match.lineNumber + index + 1,
                    content,
                    isMatch: false,
                })),
            ],
        }))
        .sort((a, b) => a.start - b.start);
    const blocks: CodeLineData[][] = [];
    for (const { start, lines } of ranges) {
        const current = blocks[blocks.length - 1];
        if (!current || start > current[current.length - 1].number) {
            blocks.push(lines);
            continue;
        }
        const first = current[0].number;
        for (const line of lines) {
            const existing = current[line.number - first];
            if (!existing) current.push(line);
            // A matching line is authoritative over another match's context.
            else if (line.isMatch) current[line.number - first] = line;
        }
    }
    return blocks;
}
