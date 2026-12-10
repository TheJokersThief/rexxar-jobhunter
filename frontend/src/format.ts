// How values from the backend are shown.
import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { Job } from "./gen/rexxar/job/v1/job_pb";

// "unknown" is not shown.
export const workModes: Record<string, string> = {
  onsite: "On-site",
  hybrid: "Hybrid",
  remote: "Remote",
};

export const when = (time: Timestamp | undefined, never = "Never") =>
  time ? timestampDate(time).toLocaleString() : never;

// The url comes from a job board, so a "javascript:" url must never be a link.
// The parsed form is returned because the browser would resolve a url such as
// "https:jobs/1" against this page.
export function webUrl(url: string) {
  const parsed = URL.parse(url);
  return parsed?.protocol === "http:" || parsed?.protocol === "https:" ? parsed.href : undefined;
}

export function salary({ salaryMin, salaryMax, salaryCurrency }: Job) {
  if (salaryMin === undefined || salaryMax === undefined) return "";
  // Intl throws on a currency code that is not three letters.
  const currency: Intl.NumberFormatOptions = /^[a-z]{3}$/i.test(salaryCurrency)
    ? { style: "currency", currency: salaryCurrency }
    : {};
  const format = new Intl.NumberFormat(undefined, { ...currency, maximumFractionDigits: 0 });
  // formatRange marks equal bounds as approximate ("~$5"), but the amount is exact.
  return salaryMin === salaryMax
    ? format.format(salaryMin)
    : format.formatRange(salaryMin, salaryMax);
}

const DAY = 24 * 60 * 60 * 1000;

// Clamped at zero because a board's clock can be ahead of this one.
export function since(time: Timestamp) {
  return Math.max(0, Date.now() - timestampDate(time).getTime());
}

export function age(time: Timestamp) {
  const days = Math.floor(since(time) / DAY);
  if (days === 0) return "today";
  return days === 1 ? "1 day ago" : `${days} days ago`;
}

// The badge colour of each Red Flag severity. Red is only for real problems.
export const severityColors: Record<string, string> = { high: "red" };
