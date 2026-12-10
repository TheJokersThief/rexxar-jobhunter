// The Jobs that the user looked at today: opened or decided on. It is only for the reward at the end of the Inbox, so it stays in this
// browser.
const KEY = "rexxar.lookedAt";

function read(now: Date): string[] {
  try {
    const stored = JSON.parse(localStorage.getItem(KEY) ?? "null");
    return stored?.day === now.toDateString() && Array.isArray(stored.ids) ? stored.ids : [];
  } catch {
    return [];
  }
}

export function recordLooked(ids: bigint[], now = new Date()) {
  const all = new Set([...read(now), ...ids.map(String)]);
  try {
    localStorage.setItem(KEY, JSON.stringify({ day: now.toDateString(), ids: [...all] }));
  } catch {
    // A full or closed storage only loses the count.
  }
}

export const lookedToday = (now = new Date()) => read(now).length;
