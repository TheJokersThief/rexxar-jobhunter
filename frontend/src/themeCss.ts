// The theme variables as one stylesheet. MantineProvider puts them in a <style>
// element, which the Content-Security-Policy of the server blocks. A
// constructed stylesheet is allowed.
import {
  convertCssVariables,
  DEFAULT_THEME,
  defaultCssVariablesResolver,
  mergeMantineTheme,
} from "@mantine/core";
import { theme } from "./theme";

export function themeCss() {
  const merged = mergeMantineTheme(DEFAULT_THEME, theme);
  return convertCssVariables(defaultCssVariablesResolver(merged), ":root");
}

export function adoptThemeCss() {
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(themeCss());
  // Adopted sheets come after the other sheets, so they replace the defaults.
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
}
