// Type-level catalogue check (never imported by the app, only type-checked by
// `tsc -b`): Sinhala and Tamil must have exactly the English keys. A missing
// key fails the "HasAllKeys" line and names the key; an extra or misspelt
// key fails the "HasNoExtraKeys" line. Placeholders and plural forms are
// checked by scripts/check-i18n.mjs.
import type { Messages } from "@/lib/i18n";
import type { messages as si } from "./si";
import type { messages as ta } from "./ta";

type Shape<T> = { [K in keyof T]: T[K] extends string ? string : Shape<T[K]> };

declare const en: Shape<Messages>;
declare const siShape: Shape<typeof si>;
declare const taShape: Shape<typeof ta>;

export const siHasAllKeys: Shape<Messages> = siShape;
export const siHasNoExtraKeys: Shape<typeof si> = en;
export const taHasAllKeys: Shape<Messages> = taShape;
export const taHasNoExtraKeys: Shape<typeof ta> = en;
