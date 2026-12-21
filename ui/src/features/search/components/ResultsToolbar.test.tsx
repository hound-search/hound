import {
    cleanup,
    fireEvent,
    render,
    screen,
    within,
} from "@testing-library/react";
import type { FormEvent } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ResultsToolbar } from "./ResultsToolbar";

afterEach(cleanup);

it("dispatches each bulk action independently without submitting an enclosing form", () => {
    const onExpandAll = vi.fn();
    const onCollapseAll = vi.fn();
    const onSubmit = vi.fn((event: FormEvent<HTMLFormElement>) =>
        event.preventDefault()
    );

    render(
        <form onSubmit={onSubmit}>
            <ResultsToolbar
                onExpandAll={onExpandAll}
                onCollapseAll={onCollapseAll}
            />
        </form>
    );

    const group = within(
        screen.getByRole("group", { name: "Search result expansion" })
    );
    fireEvent.click(group.getByRole("button", { name: "Expand all" }));
    expect(onExpandAll).toHaveBeenCalledTimes(1);
    expect(onCollapseAll).not.toHaveBeenCalled();

    fireEvent.click(group.getByRole("button", { name: "Collapse all" }));
    expect(onCollapseAll).toHaveBeenCalledTimes(1);
    expect(onExpandAll).toHaveBeenCalledTimes(1);
    expect(onSubmit).not.toHaveBeenCalled();
});
