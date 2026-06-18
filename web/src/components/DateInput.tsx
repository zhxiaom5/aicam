import type { CSSProperties, ChangeEventHandler, FocusEventHandler, MouseEventHandler } from "react";

interface DateInputProps {
  value: string;
  onChange: ChangeEventHandler<HTMLInputElement>;
  style?: CSSProperties;
  placeholder?: string;
  "aria-label": string;
}

export default function DateInput({
  value,
  onChange,
  style,
  placeholder,
  "aria-label": ariaLabel,
}: DateInputProps) {
  const openPicker = (input: HTMLInputElement) => {
    if (typeof input.showPicker !== "function") return;
    try {
      input.showPicker();
    } catch {
      // Browsers may reject showPicker outside trusted gestures; native input still works.
    }
  };

  const handleClick: MouseEventHandler<HTMLInputElement> = (event) => {
    openPicker(event.currentTarget);
  };

  const handleFocus: FocusEventHandler<HTMLInputElement> = (event) => {
    openPicker(event.currentTarget);
  };

  return (
    <input
      type="date"
      aria-label={ariaLabel}
      value={value}
      onChange={onChange}
      onClick={handleClick}
      onFocus={handleFocus}
      style={style}
      placeholder={placeholder}
    />
  );
}
