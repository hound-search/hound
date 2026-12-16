import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
    plugins: [react()],
    test: {
        environment: "jsdom",
    },
    build: {
        outDir: "../internal/ui/dist_v2",
        assetsDir: ".",
        emptyOutDir: true,
    },
    publicDir: "pub",
});
