type ChartDatum = {
  date: string;
  appearances: number;
};

function buildLastSevenDays(data: ChartDatum[]) {
  const byDate = new Map(data.map((item) => [item.date, Number(item.appearances || 0)]));
  const result: ChartDatum[] = [];
  const today = new Date();
  for (let offset = 6; offset >= 0; offset -= 1) {
    const day = new Date(today);
    day.setDate(today.getDate() - offset);
    const date = day.toISOString().slice(0, 10);
    result.push({
      date,
      appearances: byDate.get(date) || 0,
    });
  }
  return result;
}

export default function AppearanceTrend({
  data,
  color,
  emptyText,
}: {
  data: ChartDatum[];
  color: string;
  emptyText: string;
}) {
  const normalized = buildLastSevenDays(Array.isArray(data) ? data : []);
  const maxValue = Math.max(...normalized.map((item) => item.appearances), 1);
  const hasData = normalized.some((item) => item.appearances > 0);

  if (!hasData) {
    return <div style={{ fontSize: 11, color: "var(--text-muted)" }}>{emptyText}</div>;
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
      <div style={{ display: "grid", gridTemplateColumns: "repeat(7, minmax(0, 1fr))", gap: 4, alignItems: "end", height: 42 }}>
        {normalized.map((item) => (
          <div
            key={item.date}
            title={`${item.date}: ${item.appearances} 次出现`}
            style={{
              height: `${Math.max(4, (item.appearances / maxValue) * 100)}%`,
              borderRadius: "3px 3px 0 0",
              background: item.appearances > 0 ? color : "rgba(255,255,255,0.06)",
              minHeight: item.appearances > 0 ? 4 : 2,
            }}
          />
        ))}
      </div>
      <div style={{ display: "grid", gridTemplateColumns: "repeat(7, minmax(0, 1fr))", gap: 4 }}>
        {normalized.map((item) => (
          <div
            key={`${item.date}-label`}
            style={{
              fontSize: 10,
              color: "var(--text-muted)",
              textAlign: "center",
            }}
          >
            {item.date.slice(5).replace("-", "/")}
          </div>
        ))}
      </div>
    </div>
  );
}
