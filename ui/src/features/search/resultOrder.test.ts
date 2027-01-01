import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { RepoSearchResultSchema } from "../../gen/hound_pb";
import { initialRepositoryOrder } from "./resultOrder";

it("sorts by returned file count, then repository name, without changing the original list", () => {
    const results = [
        create(RepoSearchResultSchema, {
            repo: "zeta",
            files: [{ filename: "1" }, { filename: "2" }],
        }),
        create(RepoSearchResultSchema, {
            repo: "beta",
            filesWithMatch: 200,
            files: [
                {
                    filename: "1",
                    matches: [
                        { lineNumber: 1 },
                        { lineNumber: 2 },
                        { lineNumber: 3 },
                    ],
                },
            ],
        }),
        create(RepoSearchResultSchema, {
            repo: "alpha",
            files: [{ filename: "1" }, { filename: "2" }],
        }),
    ];
    expect(initialRepositoryOrder(results)).toEqual(["alpha", "zeta", "beta"]);
    expect(results.map(({ repo }) => repo)).toEqual(["zeta", "beta", "alpha"]);
});
