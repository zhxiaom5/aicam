// @vitest-environment jsdom

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import Layout from "./Layout";

vi.mock("../lib/api", () => ({
  getInferenceStatus: vi.fn().mockResolvedValue({ gpu: true, mode: "coreml" }),
  getSystemStatus: vi
    .fn()
    .mockResolvedValue({ queueLength: 0, uptime: "1m", lastError: null }),
}));

describe("Layout nav", () => {
  afterEach(() => {
    cleanup();
  });

  it("shows separate face/body management entries and danger events nav", async () => {
    render(
      <MemoryRouter initialEntries={["/persons"]}>
        <Routes>
          <Route element={<Layout />}>
            <Route path="/persons" element={<div>page</div>} />
            <Route path="/events" element={<div>events</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getAllByText("人脸管理").length).toBeGreaterThan(0);
    });
    expect(screen.getByText("人形管理")).toBeTruthy();
    expect(screen.getByText("危险事件")).toBeTruthy();
  });
});
