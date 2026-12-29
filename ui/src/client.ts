import { createClient as createRpcClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { HoundService } from "./gen/hound_pb";

export type Client = ReturnType<typeof createClient>;

/** Create a client for all Hound RPCs. Defaults to the current browser origin. */
export function createClient(baseUrl = window.location.origin) {
    return createRpcClient(HoundService, createConnectTransport({ baseUrl }));
}
