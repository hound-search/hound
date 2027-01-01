import type { Duration } from "@bufbuild/protobuf/wkt";

const millisecondsFormat = new Intl.NumberFormat("en-US", {
    maximumFractionDigits: 2,
});
const countFormat = new Intl.NumberFormat("en-US", {
    maximumFractionDigits: 0,
});

export function durationToMilliseconds({ seconds, nanos }: Duration): number {
    return Number(seconds) * 1_000 + nanos / 1_000_000;
}

export function formatMilliseconds(milliseconds: number): string {
    return `${millisecondsFormat.format(milliseconds)} ms`;
}

export function formatCount(count: number | bigint): string {
    return countFormat.format(count);
}
