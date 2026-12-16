import { cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { createHoundClient } from "./client";
import { HoundClientProvider } from "./HoundClientProvider";
import { useHoundClient } from "./useHoundClient";

afterEach(cleanup);

describe("HoundClientProvider", () => {
    it("shares the default client and preserves it across renders", () => {
        const { result, rerender } = renderHook(
            () => [useHoundClient(), useHoundClient()],
            { wrapper: HoundClientProvider },
        );
        const client = result.current[0];
        expect(client).toBeDefined();
        expect(result.current[1]).toBe(client);
        expect(client.getConfig).toBeTypeOf("function");

        rerender();
        expect(result.current[0]).toBe(client);
    });

    it("uses the injected client and follows changes to it", () => {
        let client = createHoundClient("https://first.example");
        const wrapper = ({ children }: { children: ReactNode }) => (
            <HoundClientProvider client={client}>{children}</HoundClientProvider>
        );
        const { result, rerender } = renderHook(useHoundClient, { wrapper });
        expect(result.current).toBe(client);

        client = createHoundClient("https://second.example");
        rerender();
        expect(result.current).toBe(client);
    });

    it("uses the nearest provider", () => {
        const outer = createHoundClient("https://outer.example");
        const inner = createHoundClient("https://inner.example");
        const wrapper = ({ children }: { children: ReactNode }) => (
            <HoundClientProvider client={outer}>
                <HoundClientProvider client={inner}>{children}</HoundClientProvider>
            </HoundClientProvider>
        );
        const { result } = renderHook(useHoundClient, { wrapper });
        expect(result.current).toBe(inner);
    });

    it("throws a descriptive error outside the provider", () => {
        expect(() => renderHook(useHoundClient)).toThrow(
            "useHoundClient must be used within a HoundClientProvider",
        );
    });
});
