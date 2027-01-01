import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { LoadingState } from "./LoadingState";

afterEach(cleanup);

it("updates the same live region as loading starts and finishes", () => {
    const { rerender } = render(<LoadingState message="" />);
    const status = screen.getByRole("status");
    expect(status.childElementCount).toBe(0);
    expect(status.getAttribute("aria-atomic")).toBe("true");

    rerender(<LoadingState message="Searching repositories…" />);
    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe("Searching repositories…");
    expect(status.querySelector('[aria-hidden="true"]')).toBeTruthy();

    rerender(<LoadingState message="" />);
    expect(screen.getByRole("status")).toBe(status);
    expect(status.childElementCount).toBe(0);
});
