import { create } from "@bufbuild/protobuf";
import {
    cleanup,
    fireEvent,
    render,
    screen,
    within,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { RepoSchema } from "../../../gen/hound_pb";
import { RepositorySelect } from "./RepositorySelect";

const repos = [
    create(RepoSchema, { name: "backend", displayName: "Backend source" }),
    create(RepoSchema, {
        name: "frontend",
        url: "https://example.com/org/web.git",
    }),
    create(RepoSchema, { name: "local" }),
];
const getSelect = () =>
    screen.getByRole<HTMLSelectElement>("listbox", { name: "Repositories" });
const selectedValues = () =>
    Array.from(getSelect().selectedOptions, (option) => option.value);
const getClear = () =>
    screen.getByRole<HTMLButtonElement>("button", {
        name: "Clear repository selection",
    });

afterEach(cleanup);

it("labels the native multi-select, explains an empty selection, and uses identifiers as values", () => {
    render(<RepositorySelect repos={repos} value={[]} onChange={vi.fn()} />);
    const select = getSelect();
    expect(select.multiple).toBe(true);
    expect(screen.getByLabelText("Repositories")).toBe(select);
    const hint = screen.getByText(
        "With no selection, the search includes all repositories."
    );
    expect(select.getAttribute("aria-describedby")).toBe(hint.id);
    const options = within(select).getAllByRole<HTMLOptionElement>("option");
    expect(options.map((option) => [option.textContent, option.value])).toEqual(
        [
            ["Backend source", "backend"],
            ["org / web", "frontend"],
            ["local", "local"],
        ]
    );
    expect(selectedValues()).toEqual([]);
    expect(getClear().disabled).toBe(true);
});

it("emits selected identifiers without normalizing all-selected and reflects controlled updates", () => {
    const onChange = vi.fn();
    const { rerender } = render(
        <RepositorySelect
            repos={repos}
            value={["frontend"]}
            onChange={onChange}
        />
    );
    expect(selectedValues()).toEqual(["frontend"]);

    for (const option of getSelect().options) option.selected = true;
    fireEvent.change(getSelect());
    expect(onChange).toHaveBeenCalledExactlyOnceWith([
        "backend",
        "frontend",
        "local",
    ]);
    expect(selectedValues()).toEqual(["frontend"]);

    rerender(
        <RepositorySelect
            repos={repos}
            value={["backend", "local"]}
            onChange={onChange}
        />
    );
    expect(selectedValues()).toEqual(["backend", "local"]);
    for (const option of getSelect().options) option.selected = false;
    fireEvent.change(getSelect());
    expect(onChange).toHaveBeenNthCalledWith(2, []);
});

it("offers a way to clear all selections without submitting the form", () => {
    const onChange = vi.fn();
    const onSubmit = vi.fn((event) => event.preventDefault());
    const form = (value: string[]) => (
        <form onSubmit={onSubmit}>
            <RepositorySelect repos={repos} value={value} onChange={onChange} />
        </form>
    );
    const { rerender } = render(form(["backend", "frontend"]));
    getClear().focus();
    fireEvent.click(getClear());
    expect(document.activeElement).toBe(getSelect());
    expect(onChange).toHaveBeenCalledExactlyOnceWith([]);
    expect(onSubmit).not.toHaveBeenCalled();

    rerender(form([]));
    expect(selectedValues()).toEqual([]);
    expect(getClear().disabled).toBe(true);
});

it("does not rewrite a restored selection when repository configuration is not yet available", () => {
    const value = ["frontend", "unknown"];
    const onChange = vi.fn();
    const { rerender } = render(
        <RepositorySelect repos={[]} value={value} onChange={onChange} />
    );
    expect(getSelect().disabled).toBe(true);
    expect(selectedValues()).toEqual([]);

    rerender(
        <RepositorySelect repos={repos} value={value} onChange={onChange} />
    );
    expect(getSelect().disabled).toBe(false);
    expect(selectedValues()).toEqual(["frontend"]);
    expect(onChange).not.toHaveBeenCalled();
});
