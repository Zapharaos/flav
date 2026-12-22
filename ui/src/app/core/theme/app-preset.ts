import { definePreset } from '@primeng/themes';
import Aura from '@primeng/themes/aura';

/**
 * Flav's PrimeNG theme: the Aura base preset with an amber primary palette
 * (warm, food-oriented identity — distinct from other apps built on this base).
 * The palette drives every primary-colored control across light and dark modes;
 * Aura already maps `primary.color` to `{primary.500}` (light) / `{primary.400}`
 * (dark), so overriding the ramp is enough to re-theme the whole UI.
 */
export const AppPreset = definePreset(Aura, {
  semantic: {
    primary: {
      50: '#fffbeb',
      100: '#fef3c7',
      200: '#fde68a',
      300: '#fcd34d',
      400: '#fbbf24',
      500: '#f59e0b',
      600: '#d97706',
      700: '#b45309',
      800: '#92400e',
      900: '#78350f',
      950: '#451a03',
    },
  },
});
