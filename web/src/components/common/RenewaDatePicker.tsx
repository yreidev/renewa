import { Calendar, DateField, DatePicker, Description, Label } from "@heroui/react";
import { parseDate, type DateValue } from "@internationalized/date";
import { useMemo } from "react";

interface RenewaDatePickerProps {
  label: string;
  description?: string;
  value: string | null | undefined;
  onChange: (isoDate: string | null) => void;
  variant?: "primary" | "secondary";
  isRequired?: boolean;
  isDisabled?: boolean;
  className?: string;
}

export function RenewaDatePicker({
  label,
  description,
  value,
  onChange,
  variant = "secondary",
  isRequired = false,
  isDisabled = false,
  className,
}: RenewaDatePickerProps) {
  const dateValue = useMemo<DateValue | null>(() => {
    if (!value) return null;
    try {
      return parseDate(value.slice(0, 10));
    } catch {
      return null;
    }
  }, [value]);

  return (
    <DatePicker
      className={className}
      value={dateValue}
      isRequired={isRequired}
      isDisabled={isDisabled}
      onChange={(next) => onChange(next ? next.toString() : null)}
    >
      <Label>{label}</Label>
      <DateField.Group fullWidth variant={variant}>
        <DateField.Input>
          {(segment) => <DateField.Segment segment={segment} />}
        </DateField.Input>
        <DateField.Suffix>
          <DatePicker.Trigger>
            <DatePicker.TriggerIndicator />
          </DatePicker.Trigger>
        </DateField.Suffix>
      </DateField.Group>
      {description ? <Description>{description}</Description> : null}
      <DatePicker.Popover>
        <Calendar aria-label={label}>
          <Calendar.Header>
            <Calendar.YearPickerTrigger>
              <Calendar.YearPickerTriggerHeading />
              <Calendar.YearPickerTriggerIndicator />
            </Calendar.YearPickerTrigger>
            <Calendar.NavButton slot="previous" />
            <Calendar.NavButton slot="next" />
          </Calendar.Header>
          <Calendar.Grid>
            <Calendar.GridHeader>
              {(day) => <Calendar.HeaderCell>{day}</Calendar.HeaderCell>}
            </Calendar.GridHeader>
            <Calendar.GridBody>{(date) => <Calendar.Cell date={date} />}</Calendar.GridBody>
          </Calendar.Grid>
          <Calendar.YearPickerGrid>
            <Calendar.YearPickerGridBody>
              {({ year }) => <Calendar.YearPickerCell year={year} />}
            </Calendar.YearPickerGridBody>
          </Calendar.YearPickerGrid>
        </Calendar>
      </DatePicker.Popover>
    </DatePicker>
  );
}
