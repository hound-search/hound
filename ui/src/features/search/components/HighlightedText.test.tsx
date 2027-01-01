import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { compileHighlightPattern } from "../highlighting";
import { HighlightedText } from "./HighlightedText";

afterEach(cleanup);

it("renders source HTML as text, preserving whitespace and marking only matches", () => {
    const text = '\t<script>alert("x")</script>  <img src=x>\n';
    const { container } = render(
        <HighlightedText
            text={text}
            pattern={compileHighlightPattern({ query: "script" })}
        />
    );
    expect(container.textContent).toBe(text);
    expect(container.querySelectorAll("script, img")).toHaveLength(0);
    expect(
        [...container.querySelectorAll("mark")].map((mark) => mark.textContent)
    ).toEqual(["script", "script"]);
});

it("supports plain context lines and updated submitted patterns", () => {
    const { container, rerender } = render(
        <HighlightedText text="cat dog" pattern={null} />
    );
    expect(container.querySelector("mark")).toBeNull();
    rerender(<HighlightedText text="cat dog" pattern={/dog/g} />);
    expect(container.querySelector("mark")?.textContent).toBe("dog");
    expect(container.textContent).toBe("cat dog");
});
