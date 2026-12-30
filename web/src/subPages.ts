import { unprefixed } from "./landingText";

export const subPages = ["how-it-works", "faq", "download"] as const;
export type SubPageName = (typeof subPages)[number];
export const subPageOf = (path: string): SubPageName | undefined => subPages.find((p) => unprefixed(path.replace(/\/$/, "")) === `/${p}`);
