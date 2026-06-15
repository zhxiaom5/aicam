// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import AppearanceTrend from "./AppearanceTrend";

describe("AppearanceTrend", () => {
  afterEach(() => {
    cleanup();
  });

  it("renders seven day slots even when there is only one data point", () => {
    render(
      <AppearanceTrend
        data={[{ date: new Date().toISOString().slice(0, 10), appearances: 1 }]}
        color="var(--accent-blue)"
        emptyText="近 7 天无出现记录"
      />,
    );

    const labels = screen.getAllByText(/\d{2}\/\d{2}/);
    expect(labels).toHaveLength(7);
  });

  it("shows explicit empty state when no data exists", () => {
    render(
      <AppearanceTrend
        data={[]}
        color="var(--accent-blue)"
        emptyText="近 7 天无出现记录"
      />,
    );

    expect(screen.getByText("近 7 天无出现记录")).toBeTruthy();
  });

  it("calls onSelectDate when clicking a day with appearances", () => {
    const today = new Date().toISOString().slice(0, 10);
    const onSelectDate = vi.fn();

    render(
      <AppearanceTrend
        data={[{ date: today, appearances: 3 }]}
        color="var(--accent-blue)"
        emptyText="近 7 天无出现记录"
        onSelectDate={onSelectDate}
      />,
    );

    fireEvent.click(screen.getByLabelText(`${today} 3次出现`));

    expect(onSelectDate).toHaveBeenCalledWith(today);
  });

  it("calls onSelectDate when clicking a date label with appearances", () => {
    const today = new Date().toISOString().slice(0, 10);
    const onSelectDate = vi.fn();

    render(
      <AppearanceTrend
        data={[{ date: today, appearances: 3 }]}
        color="var(--accent-blue)"
        emptyText="近 7 天无出现记录"
        onSelectDate={onSelectDate}
      />,
    );

    fireEvent.click(screen.getByLabelText(`${today} 标签`));

    expect(onSelectDate).toHaveBeenCalledWith(today);
  });
});
