/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ["./src/**/*.{js,ts,jsx,tsx,mdx}"],
  theme: {
    extend: {
      colors: {
        ink: "#05070D",
        page: "#0B0D12",
        card: "#121A2E",
        card2: "#16223A",
        line: "#1E2A44",
        brand: "#2E7DFF",
        brand2: "#3B82F6",
        violet2: "#8B5CF6",
        fog: "#E8ECF3",
        muted: "#9AA6BC",
        oddblue: "#5AA2FF",
        ok: "#22C55E",
        warn: "#F59E0B",
        danger: "#EF4444",
      },
      borderRadius: { card: "12px" },
    },
  },
  plugins: [],
};
