import { NativeSelect } from "@mantine/core";

type Props = {
  label: string;
  // Empty when there is no Override.
  value: string;
  options: string[];
  disabled: boolean;
  onChange: (value: string) => void;
};

export function OverrideSelect({ label, value, options, disabled, onChange }: Props) {
  return (
    <NativeSelect
      w={130}
      aria-label={label}
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.currentTarget.value)}
    >
      <option value="">No Override</option>
      {options.map((option) => (
        <option key={option} value={option}>
          {option}
        </option>
      ))}
    </NativeSelect>
  );
}
