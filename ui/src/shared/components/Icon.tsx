type IconName = "search" | "repo" | "up" | "down" | "right";

const paths: Record<IconName, string> = {
    search: "M11 11l4 4M12 7a5 5 0 1 1-10 0 5 5 0 0 1 10 0Z",
    repo: "M3 2h10v10H3a1.5 1.5 0 0 0 0 3h10M3 2v10m3-7h4m-4 3h4",
    up: "m4 10 4-4 4 4",
    down: "m4 6 4 4 4-4",
    right: "m6 4 4 4-4 4",
};

export function Icon({
    name,
    size = 16,
    className,
}: {
    name: IconName;
    size?: number;
    className?: string;
}) {
    return (
        <svg
            className={className}
            aria-hidden="true"
            width={size}
            height={size}
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
        >
            <path d={paths[name]} />
        </svg>
    );
}
