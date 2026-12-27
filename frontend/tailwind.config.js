/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{vue,js,ts,jsx,tsx}",
  ],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // 低饱和暖橙主题色，取自图标参考色 #FD9454
        brand: {
          50: '#FFF7F2',
          100: '#FFECE1',
          200: '#FED5BB',
          300: '#FDB892',
          400: '#FD9454',
          500: '#EF7A3C',
          600: '#C2541F',
          700: '#9D441C',
          800: '#82391A',
          900: '#6A2F16',
          950: '#3A1809',
        },
      },
    },
  },
  plugins: [],
}
