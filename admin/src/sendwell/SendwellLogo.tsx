import { SENDWELL_ACCENT } from "./brand";

/** The Sendwell mark: a white paper plane on the accent tile. Reads on light and dark backgrounds alike. */
export function SendwellLogo({ className }: { className?: string }) {
    return (
        <svg className={className} viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Sendwell">
            <rect width="32" height="32" rx="8" fill={SENDWELL_ACCENT} />
            <g transform="translate(4.5 5) scale(0.95)" stroke="#fff" strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round">
                <path d="M14.536 21.686a.5.5 0 0 0 .937-.024l6.5-19a.496.496 0 0 0-.635-.635l-19 6.5a.5.5 0 0 0-.024.937l7.93 3.18a2 2 0 0 1 1.112 1.11z" />
                <path d="m21.854 2.147-10.94 10.939" />
            </g>
        </svg>
    );
}
