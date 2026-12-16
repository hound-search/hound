import { cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { createClient } from "./client";
import { ClientProvider } from "./ClientProvider";
import { useClient } from "./useClient";

afterEach(cleanup);

describe("ClientProvider", () => {
    it("shares the default client and preserves it across renders", () => {
        const { result, rerender } = renderHook(
            () => [useClient(), useClient()],
            { wrapper: ClientProvider }
        );
        const client = result.current[0];
        expect(client).toBeDefined();
        expect(result.current[1]).toBe(client);
        expect(client.getConfig).toBeTypeOf("function");

        rerender();
        expect(result.current[0]).toBe(client);
    });

    it("uses the injected client and follows changes to it", () => {
        let client = createClient("https://first.example");
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>{children}</ClientProvider>
        );
        const { result, rerender } = renderHook(useClient, { wrapper });
        expect(result.current).toBe(client);

        client = createClient("https://second.example");
        rerender();
        expect(result.current).toBe(client);
    });

    it("uses the nearest provider", () => {
        const outer = createClient("https://outer.example");
        const inner = createClient("https://inner.example");
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={outer}>
                <ClientProvider client={inner}>{children}</ClientProvider>
            </ClientProvider>
        );
        const { result } = renderHook(useClient, { wrapper });
        expect(result.current).toBe(inner);
    });

    it("throws a descriptive error outside the provider", () => {
        expect(() => renderHook(useClient)).toThrow(
            "useClient must be used within a ClientProvider"
        );
    });
});
