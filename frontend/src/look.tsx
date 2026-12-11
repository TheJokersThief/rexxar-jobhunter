// The look of the application: the standard one, or the optional Evangelion one.
import { MantineProvider, type MantineProviderProps, NativeSelect, Text } from "@mantine/core";
import { useEffect, useSyncExternalStore } from "react";
import { ColorModeButton } from "./ColorModeButton";

type Look = "standard" | "evangelion";

const KEY = "rexxar.look";
const listeners = new Set<() => void>();
// The choice that localStorage did not take.
let unsaved: Look | undefined;

function read(): Look {
  if (unsaved) return unsaved;
  try {
    return localStorage.getItem(KEY) === "evangelion" ? "evangelion" : "standard";
  } catch {
    return "standard";
  }
}

function choose(look: Look) {
  try {
    localStorage.setItem(KEY, look);
    unsaved = undefined;
  } catch {
    unsaved = look;
  }
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useLook(): [Look, (next: Look) => void] {
  return [useSyncExternalStore(subscribe, read), choose];
}

// MantineProvider for the chosen look. The Evangelion look is dark only. The
// colour mode that the user chose stays in storage and comes back after it.
export function LookProvider(props: MantineProviderProps) {
  const [look] = useLook();
  useEffect(() => {
    if (look === "standard") return;
    // The styles and fonts of the look load only when it is on. They stay
    // loaded, so each of their rules needs this attribute.
    document.documentElement.dataset.look = look;
    void import("./evangelion");
    return () => {
      delete document.documentElement.dataset.look;
    };
  }, [look]);
  return (
    <MantineProvider {...props} forceColorScheme={look === "evangelion" ? "dark" : undefined} />
  );
}

export function LookControl() {
  const [look, setLook] = useLook();
  return (
    <>
      <div>
        <NativeSelect
          className="look"
          aria-label="Look"
          value={look}
          onChange={(event) => setLook(event.currentTarget.value as Look)}
          data={[
            { value: "standard", label: "Standard" },
            { value: "evangelion", label: "Evangelion" },
          ]}
        />
        {look === "evangelion" && (
          <Text size="xs" c="dimmed">
            Not affiliated with Evangelion
          </Text>
        )}
      </div>
      {look === "standard" && <ColorModeButton />}
    </>
  );
}
