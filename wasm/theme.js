// Runs in <head>, before the first paint, so that the page does not flash in the other theme.
const themes = { dark: "catppuccin-mocha", light: "catppuccin-latte" };
const applyTheme = (name) => {
  document.documentElement.dataset.webtuiTheme = themes[name];
  document.documentElement.style.colorScheme = name;
};
const currentTheme = () => document.documentElement.style.colorScheme;

// Storage throws when the browser blocks site data.
let savedTheme = null;
try {
  savedTheme = localStorage.getItem("theme");
} catch {}
applyTheme(savedTheme in themes ? savedTheme : matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark");
