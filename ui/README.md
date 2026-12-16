# Hound UI

From the repository root, build and run the new UI with:

```sh
make && bin/houndd --uiv2-dev
```

Run `make` before using npm commands in this directory. It installs dependencies,
generates protobuf types, and builds the UI; standalone `npm run build` without
first running `make` is not supported. Run `npm run lint` for lint checks.

Run `npm test` in this directory for a single Vitest run, or `npm test -- --watch`
while developing. Tests use jsdom and React Testing Library. `make test` from the
repository root runs the Go tests, legacy UI tests, and these UI tests.

## RPC client

After changing `../hound.proto`, run `npm run generate` from this directory
to regenerate `src/gen/hound_pb.ts` (ignored by Git). Generation uses the repository's
Go-managed Buf tool and the pinned local Protobuf-ES generator. Go must be
installed. The separate `buf.gen.yaml` leaves backend generation independent
of the npm toolchain.

Use the browser client factory to call any Hound RPC:

```ts
import { createHoundClient } from "./client";

const client = createHoundClient();
const { title, repos } = await client.getConfig({});
const response = await client.search({ query: "example", includeStats: true });
```

The default base URL is the current browser origin, where Hound serves
`/hound.HoundService/*`. Pass an explicit backend origin to
`createHoundClient(baseUrl)` when needed; a separate development origin requires
a proxy or backend CORS support. Generated message schemas, types, and the
`HoundService` descriptor are exported from `src/gen/hound_pb.ts`.

The app wraps its component tree in `HoundClientProvider`. Components and hooks
can call `useHoundClient()` from `src/useHoundClient.ts` to access the shared,
typed client. Calling the hook outside the provider throws a descriptive error.

For tests or an alternate backend, pass a stable `HoundClient` through the
provider's `client` prop. The provider uses the injected client directly; otherwise
it creates and memoizes a client for the current browser origin. No RPC is sent
until a consumer calls a client method.
