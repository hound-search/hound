import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
    plugins: [react()],
    build: {
        outDir: "../internal/ui/dist_v2",
        assetsDir: ".",
        emptyOutDir: true,
    },
    publicDir: "pub",
});
