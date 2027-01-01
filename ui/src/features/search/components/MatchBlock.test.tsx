import { create } from "@bufbuild/protobuf";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { RepoSchema } from "../../../gen/hound_pb";
import { MatchBlock } from "./MatchBlock";

afterEach(cleanup);

it("renders one keyboard-accessible block with source links, safe text and match-only highlights", () => {
    const repo = create(RepoSchema, {
        url: "https://github.com/org/project",
        urlPattern: {
            baseUrl: "{url}/blob/{rev}/{path}{anchor}",
            anchor: "#L{line}",
        },
    });
    const lines = [
        { number: 99999, content: "\tcat <script>  ", isMatch: false },
        { number: 100000, content: "cat", isMatch: true },
        { number: 100001, content: "", isMatch: false },
    ];
    const { container, rerender } = render(
        <MatchBlock
            lines={lines}
            repo={repo}
            filename="a.ts"
            revision="commit"
            pattern={/cat/g}
        />
    );
    const block = screen.getByRole("region", {
        name: "a.ts, lines 99999–100001",
    });
    expect(block.tabIndex).toBe(0);
    expect(block.style.getPropertyValue("--code-line-number-width")).toBe(
        "6ch"
    );
    expect(
        screen
            .getByRole("link", { name: "Line 100000 in a.ts" })
            .getAttribute("href")
    ).toBe("https://github.com/org/project/blob/commit/a.ts#L100000");
    expect(
        [...container.querySelectorAll("code")].map((node) => node.textContent)
    ).toEqual(lines.map((line) => line.content));
    expect(container.querySelectorAll("mark")).toHaveLength(1);
    expect(container.querySelector("script")).toBeNull();
    rerender(
        <MatchBlock
            lines={[{ number: 1, content: "dog", isMatch: true }]}
            filename="b"
            pattern={null}
        />
    );
    expect(
        screen
            .getByRole("region")
            .style.getPropertyValue("--code-line-number-width")
    ).toBe("5ch");
    expect(container.querySelector("mark")).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
});

it("renders nothing for an empty block", () => {
    const { container } = render(
        <MatchBlock lines={[]} filename="a" pattern={null} />
    );
    expect(container.childElementCount).toBe(0);
});
