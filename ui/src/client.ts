import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { HoundService } from "./gen/hound_pb";

/** Create a client for all Hound RPCs. Defaults to the current browser origin. */
export function createHoundClient(baseUrl = window.location.origin) {
    return createClient(HoundService, createConnectTransport({ baseUrl }));
}
