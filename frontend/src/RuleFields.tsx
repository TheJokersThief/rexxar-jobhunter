import {
  Button,
  Checkbox,
  Fieldset,
  Group,
  NativeSelect,
  Stack,
  Text,
  Textarea,
  TextInput,
} from "@mantine/core";
import { useId } from "react";
import {
  type CategoryDimension,
  type RedFlagSeverity,
  RuleKind,
} from "./gen/rexxar/rules/v1/rules_pb";
import { type DraftRule, describeDraft, dimensions, type RuleType, severities } from "./ruleDraft";
import { useEmbeddings } from "./useEmbeddings";

const unknownHelp: Partial<Record<RuleKind, string>> = {
  [RuleKind.REQUIRE]: "Also keeps Jobs with unknown values.",
  [RuleKind.EXCLUDE]: "Also drops Jobs with unknown values.",
  [RuleKind.WEIGHT]: "Also adds the weight to Jobs with unknown values.",
};

type Props = {
  // What the app calls the Rule.
  label: string;
  rule: DraftRule;
  error: string | undefined;
  onChange: (rule: DraftRule) => void;
  onRemove: () => void;
};

export function RuleFields({ label, rule, error, onChange, onRemove }: Props) {
  const id = useId();
  const set = (fields: Partial<DraftRule>) => onChange({ ...rule, ...fields });
  const embeddings = useEmbeddings();
  const similarity = rule.type === "similarToStarred";

  return (
    <Fieldset aria-label={label} p="sm" aria-describedby={error ? `${id}-error` : undefined}>
      <Stack gap="sm" align="start">
        <TextInput
          w="100%"
          label="Rule name (optional)"
          placeholder={describeDraft(rule)}
          maxLength={100}
          value={rule.name}
          onChange={(e) => set({ name: e.currentTarget.value })}
        />
        <Group gap="xs" align="end">
          <NativeSelect
            w={84}
            label="Mode"
            value={rule.kind}
            onChange={(e) => set({ kind: Number(e.currentTarget.value) })}
          >
            <option value={RuleKind.REQUIRE}>require</option>
            <option value={RuleKind.EXCLUDE}>exclude</option>
            <option value={RuleKind.WEIGHT}>weight</option>
          </NativeSelect>
          <NativeSelect
            w={136}
            label="Type"
            value={rule.type}
            onChange={(e) => set({ type: e.currentTarget.value as RuleType })}
          >
            <option value="age">age</option>
            <option value="location">location</option>
            <option value="title">title</option>
            <option value="salary">salary</option>
            <option value="category">category</option>
            <option value="redFlag">red flag</option>
            {/* A saved Rule keeps its type when embeddings are off. */}
            {(embeddings || similarity) && (
              <option value="similarToStarred">similar to shortlisted</option>
            )}
          </NativeSelect>
          {rule.kind === RuleKind.WEIGHT && (
            <TextInput
              label="Weight"
              w={60}
              inputMode="numeric"
              value={rule.weight}
              onChange={(e) => set({ weight: e.currentTarget.value })}
            />
          )}
          <Button
            size="compact-xs"
            mb={3}
            variant="subtle"
            color="gray"
            aria-label={`Remove Rule: ${label}`}
            onClick={onRemove}
          >
            Remove
          </Button>
        </Group>
        <Criterion rule={rule} set={set} />
        {similarity && !embeddings && (
          <Text size="xs">Embeddings are off, so every Job is unknown to this Rule.</Text>
        )}
        <div>
          <Checkbox
            label="include unknown"
            aria-describedby={`${id}-help`}
            checked={rule.includeUnknown}
            onChange={(e) => set({ includeUnknown: e.currentTarget.checked })}
          />
          <Text size="xs" c="dimmed" id={`${id}-help`}>
            {unknownHelp[rule.kind]}
          </Text>
        </div>
        {error && (
          <Text size="xs" c="red" id={`${id}-error`}>
            {error}
          </Text>
        )}
      </Stack>
    </Fieldset>
  );
}

function Criterion({ rule, set }: { rule: DraftRule; set: (fields: Partial<DraftRule>) => void }) {
  const list = (label: string, field: "countries" | "cities" | "texts" | "titles") => (
    <Textarea
      w="100%"
      label={`${label} (one per line)`}
      rows={2}
      value={rule[field]}
      onChange={(e) => set({ [field]: e.currentTarget.value })}
    />
  );
  const check = (label: string, field: "allowRemote" | "notContains") => (
    <Checkbox
      label={label}
      checked={rule[field]}
      onChange={(e) => set({ [field]: e.currentTarget.checked })}
    />
  );

  switch (rule.type) {
    case "age":
      return (
        <TextInput
          label="Maximum age in days"
          inputMode="numeric"
          value={rule.maxDays}
          onChange={(e) => set({ maxDays: e.currentTarget.value })}
        />
      );
    case "location":
      return (
        <>
          {list("Countries", "countries")}
          {list("Cities", "cities")}
          {list("Location text contains", "texts")}
          {check("allow remote", "allowRemote")}
        </>
      );
    case "title":
      return (
        <>
          {list("Title words", "titles")}
          {check("match titles that do not contain them", "notContains")}
        </>
      );
    case "salary":
      return (
        <Group gap="sm" align="end">
          <TextInput
            label="Minimum yearly salary (optional)"
            inputMode="numeric"
            value={rule.minAmount}
            onChange={(e) => set({ minAmount: e.currentTarget.value })}
          />
          <TextInput
            label="Currency"
            w={80}
            maxLength={3}
            placeholder="EUR"
            value={rule.currency}
            onChange={(e) => set({ currency: e.currentTarget.value })}
          />
        </Group>
      );
    case "category":
      return (
        <>
          <NativeSelect
            label="Category"
            value={rule.dimension}
            onChange={(e) =>
              set({ dimension: Number(e.currentTarget.value) as CategoryDimension, values: [] })
            }
          >
            {dimensions.map((d) => (
              <option key={d.id} value={d.id}>
                {d.label}
              </option>
            ))}
          </NativeSelect>
          <Group gap="sm">
            {dimensions
              .find((d) => d.id === rule.dimension)
              ?.values.map((value) => (
                <Checkbox
                  key={value}
                  label={value}
                  checked={rule.values.includes(value)}
                  onChange={(e) =>
                    set({
                      values: e.currentTarget.checked
                        ? [...rule.values, value]
                        : rule.values.filter((v) => v !== value),
                    })
                  }
                />
              ))}
          </Group>
        </>
      );
    case "similarToStarred":
      return (
        <TextInput
          label="Minimum similarity, up to 1"
          inputMode="decimal"
          value={rule.minSimilarity}
          onChange={(e) => set({ minSimilarity: e.currentTarget.value })}
        />
      );
    case "redFlag":
      return (
        <Group gap="sm" align="end">
          <NativeSelect
            label="Match by"
            value={rule.flagBy}
            onChange={(e) => set({ flagBy: e.currentTarget.value as DraftRule["flagBy"] })}
          >
            <option value="severity">severity</option>
            <option value="id">flag id</option>
          </NativeSelect>
          {rule.flagBy === "id" ? (
            <TextInput
              label="Flag id"
              value={rule.flagId}
              onChange={(e) => set({ flagId: e.currentTarget.value })}
            />
          ) : (
            <NativeSelect
              label="Minimum severity"
              value={rule.severity}
              onChange={(e) => set({ severity: Number(e.currentTarget.value) as RedFlagSeverity })}
            >
              {severities.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.label}
                </option>
              ))}
            </NativeSelect>
          )}
        </Group>
      );
  }
}
