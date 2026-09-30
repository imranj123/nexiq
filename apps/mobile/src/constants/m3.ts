/**
 * Material 3 Expressive tokens.
 *
 * Expressive leans on three things this app can carry without abandoning the
 * NEXIQ palette: a wider type scale with a genuinely large headline, a bigger
 * corner scale, and lists drawn as connected groups instead of loose cards.
 */

/** Corner size tokens, in dp. */
export const corner = {
  none: 0,
  extraSmall: 4,
  small: 8,
  medium: 12,
  large: 16,
  extraLarge: 20,
  extraLargeIncreased: 28,
  full: 999,
} as const;

/** Type scale. `size` is sp, `weight` is a Compose/RN font weight. */
export const typeScale = {
  displaySmall: { fontSize: 34, fontWeight: "700" },
  headlineMedium: { fontSize: 26, fontWeight: "600" },
  titleLarge: { fontSize: 20, fontWeight: "600" },
  titleMedium: { fontSize: 17, fontWeight: "600" },
  bodyLarge: { fontSize: 16, fontWeight: "400" },
  bodyMedium: { fontSize: 14, fontWeight: "400" },
  labelLarge: { fontSize: 14, fontWeight: "500" },
  labelMedium: { fontSize: 12, fontWeight: "500" },
} as const;

/**
 * Corner radii for one row of a connected list group. The group keeps large
 * outer corners and tight inner ones, so a run of rows reads as a single
 * object — the signature Expressive list shape.
 */
export function groupedCorners(index: number, count: number) {
  const outer = corner.extraLarge;
  const inner = corner.extraSmall;
  return {
    topStart: index === 0 ? outer : inner,
    topEnd: index === 0 ? outer : inner,
    bottomStart: index === count - 1 ? outer : inner,
    bottomEnd: index === count - 1 ? outer : inner,
  };
}
