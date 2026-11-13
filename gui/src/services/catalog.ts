export const chatTitle = (chat: SheepConversation): string => chat.Settings?.alias || chat.title || '(untitled chat)';
export const projectTitle = (project: SheepProject): string => project.alias || project.name;
export const projectHarness = (project: SheepProject, fallback: SheepHarness): SheepHarness => (project.last_harness || project.harness || project.provider || fallback) as SheepHarness;
export function activityLabel(harness?: string, date?: string): string {
  const time = date && !Number.isNaN(Date.parse(date)) ? new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(date)) : 'Not used yet';
  return `${harness || 'Default harness'} · ${time}`;
}
export function editDistance(left: string, right: string): number {
  let previous = Array.from({ length: left.length + 1 }, (_, index) => index);
  for (let row = 0; row < right.length; row++) {
    const current = [row + 1];
    for (let col = 0; col < left.length; col++) current.push(Math.min((current[col] ?? Infinity) + 1, (previous[col + 1] ?? Infinity) + 1, (previous[col] ?? Infinity) + (left[col] === right[row] ? 0 : 1)));
    previous = current;
  }
  return previous[left.length] || 0;
}
export function fuzzyScore(text: string, query: string): number {
  const value = text.toLocaleLowerCase();
  query = query.trim().toLocaleLowerCase();
  if (!query) return 1;
  const at = value.indexOf(query);
  if (at >= 0) return 1000 - Math.min(at, 800);
  let score = 0;
  const words = value.split(/[^\p{L}\p{N}_-]+/u);
  for (const term of query.split(/\s+/)) {
    const allowed = term.length <= 2 ? 0 : Math.max(1, Math.floor(term.length / 3));
    let best = 0;
    for (const word of words) {
      if (Math.abs(word.length - term.length) > allowed) continue;
      const distance = editDistance(term, word);
      if (distance <= allowed) best = Math.max(best, 200 - distance * 40);
    }
    if (!best) return 0;
    score += best;
  }
  return score;
}

export function popoverAnchor(event: MouseEvent): { x: number; y: number } {
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
  return { x: box.right, y: box.bottom };
}
