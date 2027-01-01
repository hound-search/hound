import { create } from "@bufbuild/protobuf";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ExclusionSchema, RepoSchema } from "../../gen/hound_pb";
import { ExcludedFilesTable } from "./ExcludedFilesTable";

const exclusion = (filename: string, reason: string) =>
    create(ExclusionSchema, { filename, reason });
const repo = (url: string, baseUrl: string) =>
    create(RepoSchema, { url, urlPattern: { baseUrl, anchor: "#L{line}" } });

const metadata = repo(
    "git@host:team/project.git",
    "{url}/browse/{path}{anchor}"
);

afterEach(cleanup);

it("renders named columns and pairs each filename with its reason in response order", () => {
    render(
        <ExcludedFilesTable
            exclusions={[
                exclusion("vendor/bundle.js", "Too large"),
                exclusion(".env", "Dot file"),
            ]}
        />
    );
    const table = within(screen.getByRole("table", { name: "Excluded files" }));
    expect(
        table
            .getByRole("columnheader", { name: "Filename" })
            .getAttribute("scope")
    ).toBe("col");
    expect(
        table
            .getByRole("columnheader", { name: "Reason" })
            .getAttribute("scope")
    ).toBe("col");
    const [, firstRow, secondRow] = table.getAllByRole("row");
    expect(
        within(firstRow)
            .getByRole("rowheader", { name: "vendor/bundle.js" })
            .getAttribute("scope")
    ).toBe("row");
    expect(
        within(firstRow).getByRole("cell", { name: "Too large" })
    ).toBeTruthy();
    expect(
        within(secondRow).getByRole("rowheader", { name: ".env" })
    ).toBeTruthy();
    expect(
        within(secondRow).getByRole("cell", { name: "Dot file" })
    ).toBeTruthy();
});

it("links to files using only the current repository metadata, without a line anchor", () => {
    const exclusions = [exclusion("src/config.json", "Too large")];
    const view = render(
        <ExcludedFilesTable exclusions={exclusions} repo={metadata} />
    );
    const link = () => screen.getByRole("link", { name: "src/config.json" });
    expect(link().getAttribute("href")).toBe(
        "//host/team/project/browse/src/config.json"
    );

    view.rerender(
        <ExcludedFilesTable
            exclusions={exclusions}
            repo={repo(
                "https://elsewhere/team/config.git",
                "{url}/files/{path}"
            )}
        />
    );
    expect(link().getAttribute("href")).toBe(
        "https://elsewhere/team/config/files/src/config.json"
    );
});

it.each([
    ["no repository", undefined],
    ["no URL pattern", create(RepoSchema, { url: metadata.url })],
    [
        "a template that requires a revision",
        repo(metadata.url, "{url}/blob/{rev}/{path}{anchor}"),
    ],
    ["an unsafe URL", repo(metadata.url, "javascript:alert(1)")],
])("renders plain filenames with %s", (_, selectedRepo) => {
    render(
        <ExcludedFilesTable
            exclusions={[exclusion(".env", "Dot file")]}
            repo={selectedRepo}
        />
    );
    expect(screen.getByRole("rowheader", { name: ".env" }).textContent).toBe(
        ".env"
    );
    expect(screen.queryByRole("link")).toBeNull();
});

it("renders filename and reason markup as text", () => {
    const filename = "<img src=x onerror=alert(1)>.log";
    const reason = "<strong>Too large</strong>";
    const { container } = render(
        <ExcludedFilesTable
            exclusions={[exclusion(filename, reason)]}
            repo={metadata}
        />
    );
    expect(screen.getByRole("link", { name: filename }).textContent).toBe(
        filename
    );
    expect(screen.getByRole("cell", { name: reason }).textContent).toBe(reason);
    expect(container.querySelector("img, strong")).toBeNull();
});
