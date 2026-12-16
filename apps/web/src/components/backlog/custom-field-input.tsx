import { Field, Input, Select } from "@/components/ui";
import type { Schemas } from "@/lib/api";
import { MAX_FIELD_TEXT, fieldErrorKey } from "@/lib/items";

/** The input for one custom field. Values are strings, as in `FieldInputs`. */
export function CustomFieldInput({
  field,
  value,
  error,
  onChange,
}: {
  field: Schemas["Field"];
  value: string;
  error?: string;
  onChange: (value: string) => void;
}) {
  return (
    <Field label={field.name} error={error}>
      {(p) => {
        const props = { ...p, name: fieldErrorKey(field.id) };
        switch (field.type) {
          case "select":
            return (
              <Select {...props} value={value} onChange={(e) => onChange(e.target.value)}>
                <option value="">None</option>
                {field.options?.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.name}
                  </option>
                ))}
              </Select>
            );
          case "checkbox":
            return (
              <span className="flex h-10 items-center">
                <input
                  {...props}
                  type="checkbox"
                  checked={value === "true"}
                  onChange={(e) => onChange(e.target.checked ? "true" : "")}
                  className="size-4 accent-brand"
                />
              </span>
            );
          case "date":
            return (
              <Input {...props} type="date" max="9999-12-31" value={value} onChange={(e) => onChange(e.target.value)} />
            );
          case "number":
            return <Input {...props} inputMode="decimal" value={value} onChange={(e) => onChange(e.target.value)} />;
          case "text":
            return (
              <Input {...props} value={value} maxLength={MAX_FIELD_TEXT} onChange={(e) => onChange(e.target.value)} />
            );
        }
      }}
    </Field>
  );
}
