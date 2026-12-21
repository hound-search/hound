import { create } from "@bufbuild/protobuf";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { SearchStatsSchema } from "../../../gen/hound_pb";
import { SearchStats } from "./SearchStats";

const href = "/excluded_files.html";

afterEach(cleanup);

it("labels client and server milliseconds separately and shows the exact files-opened count", () => {
    const stats = create(SearchStatsSchema, {
        duration: { seconds: 1n, nanos: 234_560_000 },
        filesOpened: 18_446_744_073_709_551_615n,
    });
    render(
        <SearchStats elapsedMs={1300.25} stats={stats} exclusionsHref={href} />
    );

    const metric = (label: string) =>
        screen.getByText(label, { selector: "dt" }).nextElementSibling
            ?.textContent;
    expect(metric("Client time")).toBe("1,300.25 ms");
    expect(metric("Server time")).toBe("1,234.56 ms");
    expect(metric("Files opened")).toBe("18,446,744,073,709,551,615");
});

it("shows the exclusions link even when a search has not provided any metrics", () => {
    const { container } = render(<SearchStats exclusionsHref={href} />);
    expect(
        screen
            .getByRole("link", { name: "Excluded files" })
            .getAttribute("href")
    ).toBe(href);
    expect(container.querySelector("dl")).toBeNull();
});

it("keeps zero distinct from missing metrics as the snapshot changes", () => {
    const { rerender } = render(
        <SearchStats elapsedMs={0} exclusionsHref={href} />
    );
    expect(screen.getByText("Client time")).toBeTruthy();
    expect(screen.getByText("0 ms")).toBeTruthy();
    expect(screen.queryByText("Server time")).toBeNull();
    expect(screen.queryByText("Files opened")).toBeNull();

    const withoutDuration = create(SearchStatsSchema, { filesOpened: 0n });
    rerender(<SearchStats stats={withoutDuration} exclusionsHref={href} />);
    expect(screen.queryByText("Client time")).toBeNull();
    expect(screen.queryByText("Server time")).toBeNull();
    expect(screen.getByText("Files opened")).toBeTruthy();
    expect(screen.getByText("0")).toBeTruthy();

    const zeroDuration = create(SearchStatsSchema, {
        duration: {},
        filesOpened: 0n,
    });
    rerender(<SearchStats stats={zeroDuration} exclusionsHref={href} />);
    expect(screen.getByText("Server time")).toBeTruthy();
    expect(screen.getByText("0 ms")).toBeTruthy();
});
