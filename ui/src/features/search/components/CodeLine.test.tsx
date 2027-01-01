import { create } from "@bufbuild/protobuf";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { RepoSchema } from "../../../gen/hound_pb";
import { CodeLine } from "./CodeLine";

afterEach(cleanup);
const repo = create(RepoSchema, {
    url: "https://github.com/org/project.git",
    urlPattern: {
        baseUrl: "{url}/blob/{rev}/{path}{anchor}",
        anchor: "#L{line}",
    },
});

it("links the line number to the indexed revision and preserves safe source text", () => {
    const content = "\t  <script>cat</script>  ";
    const { container } = render(
        <CodeLine
            repo={repo}
            filename="src/a.ts"
            revision="commit"
            line={{ number: 42, content, isMatch: true }}
            pattern={/cat/g}
        />
    );
    expect(
        screen
            .getByRole("link", { name: "Line 42 in src/a.ts" })
            .getAttribute("href")
    ).toBe("https://github.com/org/project/blob/commit/src/a.ts#L42");
    expect(container.querySelector("code")?.textContent).toBe(content);
    expect(container.querySelector("mark")?.textContent).toBe("cat");
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelectorAll("a")).toHaveLength(1);
});

it("keeps context unhighlighted and responds to line and pattern changes", () => {
    const line = { number: 1, content: "cat dog", isMatch: false };
    const { container, rerender } = render(
        <CodeLine filename="a" line={line} pattern={/cat/g} />
    );
    expect(container.querySelector("mark")).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
    rerender(
        <CodeLine
            filename="a"
            line={{ ...line, isMatch: true }}
            pattern={/dog/g}
        />
    );
    expect(container.querySelector("mark")?.textContent).toBe("dog");
});

it("retains an empty source line and a plain number with incomplete metadata", () => {
    const { container } = render(
        <CodeLine
            repo={create(RepoSchema)}
            filename="a"
            line={{ number: 123456, content: "", isMatch: true }}
            pattern={null}
        />
    );
    expect(container.querySelector("code")?.textContent).toBe("");
    expect(container.textContent).toBe("123456");
    expect(screen.queryByRole("link")).toBeNull();
});
