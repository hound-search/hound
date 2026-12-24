import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App.tsx";
import { ClientProvider } from "./ClientProvider";
import { ConfigProvider } from "./ConfigProvider";
import { SearchProvider } from "./SearchProvider";
import "./styles/global.css";

createRoot(document.getElementById("root")!).render(
    <StrictMode>
        <ClientProvider>
            <ConfigProvider>
                <SearchProvider>
                    <App />
                </SearchProvider>
            </ConfigProvider>
        </ClientProvider>
    </StrictMode>
);
