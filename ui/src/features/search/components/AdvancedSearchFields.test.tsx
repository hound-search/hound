import { create } from "@bufbuild/protobuf";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { RepoSchema } from "../../../gen/hound_pb";
import {
    hasAdvancedSearchOptions,
    type AdvancedSearchOptions,
} from "../advancedSearchOptions";
import { AdvancedSearchFields } from "./AdvancedSearchFields";

const repos = [create(RepoSchema, { name: "hound", displayName: "Hound" })];
const defaults: AdvancedSearchOptions = {
    fileRegexp: "",
    excludeFileRegexp: "",
    ignoreCase: false,
    literalSearch: false,
    repos: [],
};
const disclosure = () =>
    screen.getByRole("button", { name: "Advanced search" });
const include = () =>
    screen.getByRole<HTMLInputElement>("textbox", {
        name: "Include file paths (regex)",
    });
const exclude = () =>
    screen.getByRole<HTMLInputElement>("textbox", {
        name: "Exclude file paths (regex)",
    });
const ignoreCase = () =>
    screen.getByRole<HTMLInputElement>("checkbox", { name: "Ignore case" });
const literalSearch = () =>
    screen.getByRole<HTMLInputElement>("checkbox", {
        name: "Use string literally",
    });
const repositorySelect = () =>
    screen.getByRole<HTMLSelectElement>("listbox", { name: "Repositories" });

afterEach(cleanup);

it("toggles a labeled disclosure without submitting or dropping draft values", () => {
    const onSubmit = vi.fn((event) => event.preventDefault());
    function Form() {
        const [value, setValue] = useState(defaults);
        const [expanded, setExpanded] = useState(false);
        return (
            <form onSubmit={onSubmit}>
                <AdvancedSearchFields
                    repos={repos}
                    value={value}
                    onChange={(patch) =>
                        setValue((current) => ({ ...current, ...patch }))
                    }
                    expanded={expanded}
                    onExpandedChange={setExpanded}
                />
            </form>
        );
    }

    render(<Form />);
    const button = disclosure();
    const panel = document.getElementById(
        button.getAttribute("aria-controls") ?? ""
    );
    expect(panel?.hidden).toBe(true);
    expect(button.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByRole("textbox")).toBeNull();

    fireEvent.click(button);
    expect(panel?.hidden).toBe(false);
    expect(button.getAttribute("aria-expanded")).toBe("true");
    fireEvent.change(include(), { target: { value: "^ui/" } });
    fireEvent.click(ignoreCase());

    fireEvent.click(button);
    expect(panel?.hidden).toBe(true);
    expect(screen.queryByRole("checkbox")).toBeNull();
    fireEvent.click(button);
    expect(include().value).toBe("^ui/");
    expect(ignoreCase().checked).toBe(true);
    expect(onSubmit).not.toHaveBeenCalled();
});

it("reports one draft field at a time and leaves repository keyboard events native", () => {
    const onChange = vi.fn();
    const onExpandedChange = vi.fn();
    render(
        <AdvancedSearchFields
            repos={repos}
            value={defaults}
            onChange={onChange}
            expanded
            onExpandedChange={onExpandedChange}
        />
    );

    fireEvent.change(include(), { target: { value: " [a-z] " } });
    fireEvent.change(exclude(), { target: { value: "vendor/" } });
    fireEvent.click(ignoreCase());
    fireEvent.click(literalSearch());
    const select = repositorySelect();
    expect(fireEvent.keyDown(select, { key: "ArrowDown" })).toBe(true);
    expect(onExpandedChange).not.toHaveBeenCalled();
    select.options[0].selected = true;
    fireEvent.change(select);

    expect(onChange.mock.calls).toEqual([
        [{ fileRegexp: " [a-z] " }],
        [{ excludeFileRegexp: "vendor/" }],
        [{ ignoreCase: true }],
        [{ literalSearch: true }],
        [{ repos: ["hound"] }],
    ]);
    expect(include().value).toBe("");
    expect(ignoreCase().checked).toBe(false);
});

it("reflects restored draft values and lets the form open the disclosure on restoration", () => {
    const onChange = vi.fn();
    const onExpandedChange = vi.fn();
    const restored = {
        fileRegexp: "^src/",
        excludeFileRegexp: "_test\\.go$",
        ignoreCase: true,
        literalSearch: true,
        repos: ["hound"],
    };
    const fields = (value: AdvancedSearchOptions) => (
        <AdvancedSearchFields
            repos={repos}
            value={value}
            onChange={onChange}
            expanded={hasAdvancedSearchOptions(value)}
            onExpandedChange={onExpandedChange}
        />
    );
    const { rerender } = render(fields(defaults));
    expect(disclosure().getAttribute("aria-expanded")).toBe("false");

    rerender(fields(restored));
    expect(disclosure().getAttribute("aria-expanded")).toBe("true");
    expect(include().value).toBe(restored.fileRegexp);
    expect(exclude().value).toBe(restored.excludeFileRegexp);
    expect(ignoreCase().checked).toBe(true);
    expect(literalSearch().checked).toBe(true);
    expect(repositorySelect().value).toBe("hound");
    expect(onChange).not.toHaveBeenCalled();
    expect(onExpandedChange).not.toHaveBeenCalled();
});

it("recognizes every advanced option independently and ignores whitespace-only paths", () => {
    expect(hasAdvancedSearchOptions(defaults)).toBe(false);
    expect(
        hasAdvancedSearchOptions({
            ...defaults,
            fileRegexp: " ",
            excludeFileRegexp: "\t",
        })
    ).toBe(false);
    const patches: Partial<AdvancedSearchOptions>[] = [
        { fileRegexp: "src" },
        { excludeFileRegexp: "vendor" },
        { ignoreCase: true },
        { literalSearch: true },
        { repos: ["not-loaded-yet"] },
    ];
    for (const patch of patches) {
        expect(hasAdvancedSearchOptions({ ...defaults, ...patch })).toBe(true);
    }
});
