import { ActionIcon, useMantineColorScheme } from "@mantine/core";

// "auto" follows the system. Mantine keeps the choice in localStorage.
const next = { auto: "light", light: "dark", dark: "auto" } as const;
const icon = { auto: "◐", light: "☀", dark: "☾" };

export function ColorModeButton() {
  // Without this, Mantine adds a <style> element, which the server blocks.
  const { colorScheme, setColorScheme } = useMantineColorScheme({ keepTransitions: true });
  const label = `Colour mode: ${colorScheme}. Change to ${next[colorScheme]}`;
  return (
    <ActionIcon
      variant="default"
      aria-label={label}
      title={label}
      onClick={() => setColorScheme(next[colorScheme])}
    >
      {icon[colorScheme]}
    </ActionIcon>
  );
}
