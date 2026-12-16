import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App.tsx";
import { HoundClientProvider } from "./HoundClientProvider";
import { HoundConfigProvider } from "./HoundConfigProvider";
import { HoundSearchProvider } from "./HoundSearchProvider";
import "./main.scss";

createRoot(document.getElementById("root")!).render(
    <StrictMode>
        <HoundClientProvider>
            <HoundConfigProvider>
                <HoundSearchProvider>
                    <App />
                </HoundSearchProvider>
            </HoundConfigProvider>
        </HoundClientProvider>
    </StrictMode>
);
