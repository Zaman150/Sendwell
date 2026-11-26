import type { DashboardDailyStats } from "@/lib/api/models/app/analytics/DashboardOverview";

type Metric = "sent" | "replies" | "opens" | "clicks";

const isoDay = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/** The last `days` calendar days ending today, with a zero row for any day the trend left out. */
export function dailySeries(trend: DashboardDailyStats[], days: number, today = new Date()): DashboardDailyStats[] {
    const byDay = new Map(trend.map((d) => [d.date.slice(0, 10), d]));
    const out: DashboardDailyStats[] = [];
    for (let i = days - 1; i >= 0; i--) {
        const day = new Date(today.getFullYear(), today.getMonth(), today.getDate() - i);
        const key = isoDay(day);
        out.push(byDay.get(key) ?? { date: key, sent: 0, opens: 0, clicks: 0, replies: 0 });
    }
    return out;
}

export function sumOver(rows: DashboardDailyStats[], metric: Metric): number {
    return rows.reduce((n, d) => n + d[metric], 0);
}

/** This week against the seven days before it; change is null when there is nothing to compare with. */
export function weekChange(series: DashboardDailyStats[], metric: Metric): { current: number; previous: number; change: number | null } {
    const current = sumOver(series.slice(-7), metric);
    const previous = series.length >= 14 ? sumOver(series.slice(-14, -7), metric) : 0;
    const change = previous > 0 ? Math.round(((current - previous) / previous) * 100) : null;
    return { current, previous, change };
}

export function greeting(now: Date): string {
    const h = now.getHours();
    return h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

/** An SVG path through the points with gentle curves (Catmull-Rom as cubic Béziers). */
export function smoothPath(points: [number, number][]): string {
    if (points.length === 0) return "";
    let d = `M${points[0][0]},${points[0][1]}`;
    for (let i = 0; i < points.length - 1; i++) {
        const [x0, y0] = points[Math.max(i - 1, 0)];
        const [x1, y1] = points[i];
        const [x2, y2] = points[i + 1];
        const [x3, y3] = points[Math.min(i + 2, points.length - 1)];
        d += ` C${x1 + (x2 - x0) / 6},${y1 + (y2 - y0) / 6} ${x2 - (x3 - x1) / 6},${y2 - (y3 - y1) / 6} ${x2},${y2}`;
    }
    return d;
}
