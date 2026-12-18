import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { LineMatchSchema } from "../../gen/hound_pb";
import { coalesceMatches } from "./matchBlocks";

it("merges overlapping context, retaining blank lines, spacing and matching flags", () => {
    const matches = [
        create(LineMatchSchema, {
            lineNumber: 3,
            line: "\tcat  ",
            before: ["", "context"],
            after: ["cat", ""],
        }),
        create(LineMatchSchema, {
            lineNumber: 4,
            line: "cat",
            before: ["context", "\tcat  "],
            after: ["", "end"],
        }),
    ];
    const snapshot = structuredClone(matches);
    expect(coalesceMatches(matches)).toEqual([
        [
            { number: 1, content: "", isMatch: false },
            { number: 2, content: "context", isMatch: false },
            { number: 3, content: "\tcat  ", isMatch: true },
            { number: 4, content: "cat", isMatch: true },
            { number: 5, content: "", isMatch: false },
            { number: 6, content: "end", isMatch: false },
        ],
    ]);
    expect(matches).toEqual(snapshot);
});

it("sorts ranges, merges contained/duplicate matches and keeps adjacent and disjoint ranges separate", () => {
    const match = (
        lineNumber: number,
        before: string[] = [],
        after: string[] = []
    ) =>
        create(LineMatchSchema, {
            lineNumber,
            line: String(lineNumber),
            before,
            after,
        });
    const blocks = coalesceMatches([
        match(20),
        match(5),
        match(3, ["1", "2"], ["4"]),
        match(2),
        match(3),
    ]);
    expect(blocks.map((block) => block.map((line) => line.number))).toEqual([
        [1, 2, 3, 4],
        [5],
        [20],
    ]);
    expect(
        blocks[0].filter((line) => line.isMatch).map((line) => line.number)
    ).toEqual([2, 3]);
    expect(coalesceMatches([])).toEqual([]);
});
