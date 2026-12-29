import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
    plugins: [react()],
    test: {
        environment: "jsdom",
        // Reuse jsdom setup per worker while keeping test files isolated.
        pool: "vmThreads",
    },
    build: {
        outDir: "../internal/ui/dist_v2",
        assetsDir: ".",
        emptyOutDir: true,
    },
    publicDir: "pub",
});
