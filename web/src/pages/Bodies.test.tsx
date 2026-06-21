// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";

import BodiesPage from "./Bodies";

vi.mock("../lib/api", () => ({
  getBodies: vi.fn().mockResolvedValue([]),
  getBodyChart: vi.fn().mockResolvedValue([]),
  getPersons: vi.fn().mockResolvedValue([]),
  getSettings: vi.fn().mockResolvedValue({
    identityCategories: [
      { value: "child", label: "孩子", builtin: true },
      { value: "family", label: "家人", builtin: true },
      { value: "stranger", label: "陌生人", builtin: true },
      { value: "unknown", label: "未分类", builtin: true },
      { value: "visitor", label: "访客", builtin: false },
    ],
  }),
  linkBodyToFace: vi.fn(),
  mergeBodies: vi.fn(),
  toThumbnailUrl: vi.fn((path: string) => `/api/thumbnails?path=${path}`),
  unlinkBodyFromFace: vi.fn(),
  updateBody: vi.fn(),
}));

describe("BodiesPage", () => {
  afterEach(() => {
    cleanup();
  });

  it("shows real empty state without mock identity cards", async () => {
    render(
      <MemoryRouter>
        <BodiesPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("暂无人形候选身份")).toBeTruthy();
    });
    expect(screen.getByText("人形管理")).toBeTruthy();
    expect(screen.getByText(/尚未产出人形 embedding/)).toBeTruthy();
  });

  it("renders real body thumbnail when thumbnailPath exists", async () => {
    const { getBodies } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 1,
        label: "Body-1",
        category: "unknown",
        thumbnailPath: "body-1.jpg",
        appearanceCount: 3,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);

    render(
      <MemoryRouter>
        <BodiesPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      const thumbnail = screen.getByAltText("Body-1");
      expect(thumbnail).toBeTruthy();
      expect(thumbnail.getAttribute("style")).toContain("width: auto");
      expect(thumbnail.getAttribute("style")).toContain("height: 180px");
      expect(thumbnail.getAttribute("style")).toContain("object-fit: contain");
    });
  });

  it("opens a larger body preview when clicking thumbnail", async () => {
    const { getBodies } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 1,
        label: "Body-1",
        category: "unknown",
        thumbnailPath: "body-1.jpg",
        appearanceCount: 3,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);

    render(
      <MemoryRouter>
        <BodiesPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByAltText("Body-1")).toBeTruthy();
    });
    fireEvent.click(screen.getByAltText("Body-1"));

    await waitFor(() => {
      expect(screen.getByText("人形预览")).toBeTruthy();
      expect(screen.getByAltText("Body-1 大图")).toBeTruthy();
    });

    fireEvent.click(screen.getByText("关闭"));
    await waitFor(() => {
      expect(screen.queryByText("人形预览")).toBeNull();
    });
  });

  it("uses category options from settings", async () => {
    const { getBodies } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 2,
        label: "Body-2",
        category: "visitor",
        thumbnailPath: "",
        appearanceCount: 1,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);

    render(
      <MemoryRouter>
        <BodiesPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("访客")).toBeTruthy();
    });
  });

  it("navigates to filtered search when clicking a trend bar date", async () => {
    const today = new Date().toISOString().slice(0, 10);
    const { getBodies, getBodyChart } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 3,
        label: "Body-3",
        category: "unknown",
        thumbnailPath: "",
        appearanceCount: 1,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);
    vi.mocked(getBodyChart).mockResolvedValueOnce([
      { date: today, appearances: 4 },
    ] as any);

    render(
      <MemoryRouter initialEntries={["/bodies"]}>
        <Routes>
          <Route path="/bodies" element={<BodiesPage />} />
          <Route path="/search" element={<div>录像检索页</div>} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByLabelText(`${today} 4次出现`)).toBeTruthy();
    });
    fireEvent.click(screen.getByLabelText(`${today} 4次出现`));

    await waitFor(() => {
      expect(screen.getByText("录像检索页")).toBeTruthy();
    });
  });

  it("navigates to settings category section when clicking 管理分类", async () => {
    const { getBodies } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 4,
        label: "Body-4",
        category: "unknown",
        thumbnailPath: "",
        appearanceCount: 1,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);

    render(
      <MemoryRouter initialEntries={["/bodies"]}>
        <Routes>
          <Route path="/bodies" element={<BodiesPage />} />
          <Route path="/settings" element={<div>系统设置页</div>} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("管理分类")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("管理分类"));

    await waitFor(() => {
      expect(screen.getByText("系统设置页")).toBeTruthy();
    });
  });

  it("opens batch merge dialog and submits the chosen target body", async () => {
    const { getBodies, mergeBodies } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 1,
        label: "Body-A",
        category: "family",
        thumbnailPath: "body-a.jpg",
        appearanceCount: 2,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
      {
        id: 2,
        label: "Body-B",
        category: "unknown",
        thumbnailPath: "body-b.jpg",
        appearanceCount: 8,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);
    vi.mocked(mergeBodies).mockResolvedValueOnce({ status: "ok" } as any);

    render(
      <MemoryRouter>
        <BodiesPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("Body-A")).toBeTruthy();
      expect(screen.getByText("Body-B")).toBeTruthy();
    });

    fireEvent.click(screen.getByLabelText("选择人形-1"));
    fireEvent.click(screen.getByLabelText("选择人形-2"));
    fireEvent.click(screen.getByText("批量合并 2 组"));

    await waitFor(() => {
      expect(screen.getByText("合并人形身份")).toBeTruthy();
    });
    expect((screen.getByLabelText("保留Body-B") as HTMLInputElement).checked).toBe(true);

    fireEvent.click(screen.getByLabelText("保留Body-A"));
    fireEvent.click(screen.getByText("确认合并"));

    await waitFor(() => {
      expect(mergeBodies).toHaveBeenCalledWith({
        bodyIds: [1, 2],
        targetId: 1,
        targetLabel: "Body-A",
      });
    });
  });
});
