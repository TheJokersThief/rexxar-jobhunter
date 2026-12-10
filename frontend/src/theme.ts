import {
  Button,
  Checkbox,
  createTheme,
  NativeSelect,
  rem,
  Table,
  Textarea,
  TextInput,
} from "@mantine/core";

// The one look of the application. Change colours, type and spacing here.
export const theme = createTheme({
  // The warm accent, for what is worth your time.
  primaryColor: "amber",
  primaryShade: { light: 8, dark: 8 },
  fontFamily: "system-ui, -apple-system, 'Segoe UI', sans-serif",
  headings: {
    fontFamily: "system-ui, -apple-system, 'Segoe UI', sans-serif",
    sizes: { h1: { fontSize: rem(14) }, h2: { fontSize: rem(14) }, h3: { fontSize: rem(14) } },
  },
  fontSizes: { xs: rem(12), sm: rem(13), md: rem(14), lg: rem(16), xl: rem(18) },
  spacing: { xs: rem(4), sm: rem(8), md: rem(12), lg: rem(16), xl: rem(24) },
  radius: { xs: rem(2), sm: rem(3), md: rem(4), lg: rem(6), xl: rem(8) },
  defaultRadius: "sm",
  cursorType: "pointer",
  components: {
    Button: Button.extend({ defaultProps: { size: "compact-sm", variant: "default" } }),
    Checkbox: Checkbox.extend({ defaultProps: { size: "xs" } }),
    NativeSelect: NativeSelect.extend({ defaultProps: { size: "xs" } }),
    Table: Table.extend({ defaultProps: { verticalSpacing: 4, horizontalSpacing: "sm" } }),
    TextInput: TextInput.extend({ defaultProps: { size: "xs" } }),
    Textarea: Textarea.extend({ defaultProps: { size: "xs" } }),
  },
  // Neutral greys. Mantine has blue greys by default.
  colors: {
    amber: [
      "#fffbeb",
      "#fef3c7",
      "#fde68a",
      "#fcd34d",
      "#fbbf24",
      "#f59e0b",
      "#d97706",
      "#b45309",
      "#92400e",
      "#78350f",
    ],
    gray: [
      "#fafafa",
      "#f4f4f4",
      "#ececec",
      "#dedede",
      "#cecece",
      "#adadad",
      "#6b6b6b",
      "#4d4d4d",
      "#333333",
      "#1f1f1f",
    ],
    dark: [
      "#d4d4d4",
      "#bcbcbc",
      "#989898",
      "#6e6e6e",
      "#424242",
      "#363636",
      "#2c2c2c",
      "#1c1c1c",
      "#161616",
      "#101010",
    ],
  },
});
