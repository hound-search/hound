import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { EmptyState } from "./EmptyState";

afterEach(cleanup);

it("shows the caller's empty-state copy as ordinary text, not an alert", () => {
    const { rerender } = render(<EmptyState message="No matching files." />);
    expect(screen.getByText("No matching files.").tagName).toBe("P");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();

    rerender(<EmptyState message="No excluded files." />);
    expect(screen.queryByText("No matching files.")).toBeNull();
    expect(screen.getByText("No excluded files.")).toBeTruthy();
});
