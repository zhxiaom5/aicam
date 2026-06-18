// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import DateInput from "./DateInput";

describe("DateInput", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("opens the native date picker when clicking the input body", () => {
    const showPicker = vi.fn();
    Object.defineProperty(HTMLInputElement.prototype, "showPicker", {
      configurable: true,
      value: showPicker,
    });

    render(
      <DateInput
        aria-label="开始日期"
        value=""
        onChange={() => undefined}
      />,
    );

    fireEvent.click(screen.getByLabelText("开始日期"));

    expect(showPicker).toHaveBeenCalledTimes(1);
  });

  it("opens the native date picker when focusing the input", () => {
    const showPicker = vi.fn();
    Object.defineProperty(HTMLInputElement.prototype, "showPicker", {
      configurable: true,
      value: showPicker,
    });

    render(
      <DateInput
        aria-label="结束日期"
        value=""
        onChange={() => undefined}
      />,
    );

    fireEvent.focus(screen.getByLabelText("结束日期"));

    expect(showPicker).toHaveBeenCalledTimes(1);
  });
});
