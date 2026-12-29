import { create } from "@bufbuild/protobuf";
import { DurationSchema } from "@bufbuild/protobuf/wkt";
import { expect, it } from "vitest";
import {
    durationToMilliseconds,
    formatCount,
    formatMilliseconds,
} from "./formatters";

it("converts protobuf seconds and nanos to fractional milliseconds without 32-bit truncation", () => {
    expect(durationToMilliseconds(create(DurationSchema))).toBe(0);
    expect(
        durationToMilliseconds(create(DurationSchema, { nanos: 250_000 }))
    ).toBe(0.25);
    expect(
        durationToMilliseconds(
            create(DurationSchema, {
                seconds: 3_000_000_000n,
                nanos: 876_500_000,
            })
        )
    ).toBe(3_000_000_000_876.5);
    expect(
        durationToMilliseconds(
            create(DurationSchema, { seconds: -2n, nanos: -250_000_000 })
        )
    ).toBe(-2250);
});

it("formats milliseconds with grouping and at most two fractional digits", () => {
    expect(formatMilliseconds(0)).toBe("0 ms");
    expect(formatMilliseconds(1_234.876)).toBe("1,234.88 ms");
});

it("formats bigint counts directly, preserving every digit of a uint64", () => {
    expect(formatCount(0n)).toBe("0");
    expect(formatCount(1_234)).toBe("1,234");
    expect(formatCount(18_446_744_073_709_551_615n)).toBe(
        "18,446,744,073,709,551,615"
    );
});
