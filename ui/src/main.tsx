import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App.tsx";
import { HoundClientProvider } from "./HoundClientProvider";
import "./main.scss";

createRoot(document.getElementById("root")!).render(
    <StrictMode>
        <HoundClientProvider>
            <App />
        </HoundClientProvider>
    </StrictMode>
);
