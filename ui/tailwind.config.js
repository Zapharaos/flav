import PrimeUI from 'tailwindcss-primeui';

/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./src/**/*.{html,ts}'],
  darkMode: ['selector', '[class~="dark"]'],
  theme: {
    extend: {
      // Readable in both themes: see the --text-* variables in src/styles.scss.
      textColor: {
        'surface-400': 'color-mix(in srgb, var(--text-faint) calc(100% * <alpha-value>), transparent)',
        'surface-500': 'color-mix(in srgb, var(--text-muted) calc(100% * <alpha-value>), transparent)',
        'primary-500': 'color-mix(in srgb, var(--text-accent) calc(100% * <alpha-value>), transparent)',
        'primary-600': 'color-mix(in srgb, var(--text-accent) calc(100% * <alpha-value>), transparent)',
        'red-500': 'color-mix(in srgb, var(--text-danger) calc(100% * <alpha-value>), transparent)',
      },
    },
  },
  plugins: [PrimeUI],
};
