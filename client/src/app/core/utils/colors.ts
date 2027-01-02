/**
 * Golden angle conjugate (in degrees), used to distribute hues evenly.
 * Each subsequent color is offset by this amount, which avoids collisions
 * for a very large number of items.
 */
const GOLDEN_ANGLE = 137.508;

/**
 * Base color definition in HSL. Fixed saturation/lightness keeps the
 * generated colors readable on both light and dark map styles.
 */
const BASE_HUE = 20;
const BASE_SATURATION = 85;
const BASE_LIGHTNESS = 55;

/**
 * Generates a distinct color for every index. The hue is derived from the
 * golden angle, so the first 12 colors are still close to the original
 * hand-tuned palette while arbitrary larger workout counts keep producing
 * new, well-distinguishable colors.
 */
export function trackColor(index: number): string {
  const hue = (BASE_HUE + index * GOLDEN_ANGLE) % 360;
  return `hsl(${hue.toFixed(1)}, ${BASE_SATURATION}%, ${BASE_LIGHTNESS}%)`;
}
