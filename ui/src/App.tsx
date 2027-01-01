import { AppShell } from "./app/AppShell";
import { ExcludedFilesPage } from "./features/exclusions/ExcludedFilesPage";
import { SearchPage } from "./features/search/SearchPage";

const homeHref = "/";
const exclusionsHref = "/excluded_files.html";

export default function App() {
    // Each route loads its own document. The search feature owns history
    // entries within the search document; the shell does not intercept links.
    const isExclusions = window.location.pathname === exclusionsHref;
    return (
        <AppShell
            isExclusions={isExclusions}
            homeHref={homeHref}
            exclusionsHref={exclusionsHref}
        >
            {isExclusions ? (
                <ExcludedFilesPage homeHref={homeHref} />
            ) : (
                <SearchPage exclusionsHref={exclusionsHref} />
            )}
        </AppShell>
    );
}
