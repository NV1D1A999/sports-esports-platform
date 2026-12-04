/** @type {import('tailwindcss').Config} */
const tokens = require("../design/tokens.json");

module.exports = {
  content: ["./src/**/*.{js,ts,jsx,tsx,mdx}"],
  theme: {
    extend: {
      colors: {
        ink: tokens.color.bg,
        page: tokens.color.surface,
        card: tokens.color.card,
        card2: tokens.color.card2,
        line: tokens.color.line,
        brand: tokens.color.brand,
        brand2: tokens.color.brand2,
        violet2: tokens.color.violet,
        fog: tokens.color.text,
        muted: tokens.color.muted,
        oddblue: tokens.color.odds,
        ok: tokens.color.ok,
        warn: tokens.color.warn,
        danger: tokens.color.danger,
      },
      borderRadius: {
        card: tokens.radius.card,
        lg2: tokens.radius.lg,
      },
      transitionDuration: {
        fast: tokens.motion.fast,
        base: tokens.motion.base,
        slow: tokens.motion.slow,
      },
    },
  },
  plugins: [],
};
