/** One `##` block of a report: its heading, and everything under it. */
export type ReportSection = { title: string; body: string }

/** A report split into the part that is always shown and the parts that fold. */
export type ReportSections = { lead: string; sections: ReportSection[] }

/** A heading only starts a section at the start of a line, and only at `##`. */
const H2 = /^##[ \t]+(.+?)[ \t]*$/

/**
 * splitReport separates a report's lead-in from its `##` sections.
 *
 * `lead` is whatever sits above the first `##`. The prompts ask for the
 * conclusion and its evidence to go there precisely so this function can find
 * them without parsing prose.
 *
 * One rule covers three shapes, so no version check is needed:
 *
 * - a report in the current format leads with the conclusion, and its four
 *   sections fold;
 * - a report written before the format existed opens straight into a heading,
 *   so `lead` comes back empty and all of it folds — no migration;
 * - a report with no headings at all comes back entirely as `lead`. That is the
 *   fallback that matters: a model which ignored the format must not have its
 *   report hidden behind a fold that was never created.
 *
 * `###` and deeper stay inside the section they belong to.
 */
export function splitReport(md: string): ReportSections {
  const leadLines: string[] = []
  const sections: ReportSection[] = []
  let current: { title: string; lines: string[] } | null = null

  for (const line of md.split('\n')) {
    const heading = H2.exec(line)
    if (heading) {
      if (current) sections.push({ title: current.title, body: current.lines.join('\n').trim() })
      current = { title: heading[1], lines: [] }
      continue
    }
    ;(current ? current.lines : leadLines).push(line)
  }
  if (current) sections.push({ title: current.title, body: current.lines.join('\n').trim() })

  return { lead: leadLines.join('\n').trim(), sections }
}
