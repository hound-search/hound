import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { FormEvent } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ErrorMessage } from "./ErrorMessage";

afterEach(cleanup);

it("announces caller-provided error text without interpreting markup or showing an unavailable retry", () => {
    const message = "Could not load <em>settings</em>.";
    const { container } = render(<ErrorMessage message={message} />);
    expect(screen.getByRole("alert").textContent).toBe(message);
    expect(container.querySelector("em")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
});

it("renders retry outside the alert and invokes the callback without submitting a form", () => {
    const onRetry = vi.fn();
    const onSubmit = vi.fn((event: FormEvent<HTMLFormElement>) =>
        event.preventDefault()
    );
    render(
        <form onSubmit={onSubmit}>
            <ErrorMessage message="Could not search." onRetry={onRetry} />
        </form>
    );
    const button = screen.getByRole("button", { name: "Retry" });
    expect(screen.getByRole("alert").contains(button)).toBe(false);
    fireEvent.click(button);
    expect(onRetry).toHaveBeenCalledTimes(1);
    expect(onSubmit).not.toHaveBeenCalled();
});

it("supports a context-specific retry label", () => {
    render(
        <ErrorMessage
            message="Could not load repositories."
            onRetry={vi.fn()}
            retryLabel="Retry loading repositories"
        />
    );
    expect(
        screen.getByRole("button", { name: "Retry loading repositories" })
    ).toBeTruthy();
});
