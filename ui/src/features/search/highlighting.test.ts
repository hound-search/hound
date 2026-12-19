import { describe, expect, it } from "vitest";
import { compileHighlightPattern, segmentHighlights } from "./highlighting";

const highlighted = (text: string, query: string, options = {}) =>
    segmentHighlights(text, compileHighlightPattern({ query, ...options }));

describe("highlighting", () => {
    it("segments repeated matches while preserving whitespace and unmatched text", () => {
        expect(highlighted("\tcat cat!  ", "cat")).toEqual([
            { text: "\t", isMatch: false },
            { text: "cat", isMatch: true },
            { text: " ", isMatch: false },
            { text: "cat", isMatch: true },
            { text: "!  ", isMatch: false },
        ]);
    });

    it("supports regex, literal escaping, ignore case, and leading Go flags", () => {
        expect(
            highlighted("CAT cot", "c.t", { ignoreCase: true })
                .filter((s) => s.isMatch)
                .map((s) => s.text)
        ).toEqual(["CAT", "cot"]);
        expect(
            highlighted("a.b axb", "a.b", { literalSearch: true })[0]
        ).toEqual({ text: "a.b", isMatch: true });
        expect(highlighted("A\nb", "(?i)(?ms)^a.b$")).toEqual([
            { text: "A\nb", isMatch: true },
        ]);
        const punctuation = "[a] \\ .*+?^${}()|";
        expect(
            highlighted(punctuation, punctuation, { literalSearch: true })
        ).toEqual([{ text: punctuation, isMatch: true }]);
        expect(
            highlighted("(?i)", "(?i)", { literalSearch: true })[0].isMatch
        ).toBe(true);
    });

    it("falls back for empty, invalid, and unsupported patterns", () => {
        for (const query of ["", "[", "(?P<name>foo)", "(?U)foo"]) {
            expect(highlighted("foo", query)).toEqual([
                { text: "foo", isMatch: false },
            ]);
        }
        expect(highlighted("", "foo")).toEqual([]);
    });

    it("terminates zero-length matches without losing later matches or Unicode text", () => {
        expect(highlighted("ab", "(?=a)|b")).toEqual([
            { text: "a", isMatch: false },
            { text: "b", isMatch: true },
        ]);
        expect(segmentHighlights("😀b", /(?:)/gu)).toEqual([
            { text: "😀b", isMatch: false },
        ]);
        expect(highlighted("ab", "$")).toEqual([
            { text: "ab", isMatch: false },
        ]);
    });

    it("does not consume shared regex state across lines", () => {
        const pattern = /a/g;
        pattern.lastIndex = 5;
        expect(segmentHighlights("a", pattern)).toEqual(
            segmentHighlights("a", pattern)
        );
        expect(pattern.lastIndex).toBe(5);
    });
});
