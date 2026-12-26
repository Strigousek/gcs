export interface TreeRow {
  id: string
  depth: number
  container: boolean
}

/** Returns the rows that no collapsed container hides. Containers come directly ahead of what they hold. */
export function visibleRows<T extends TreeRow>(rows: T[], collapsed: ReadonlySet<string>): T[] {
  let hiddenBelow = Infinity
  return rows.filter((row) => {
    if (row.depth > hiddenBelow) return false
    hiddenBelow = row.container && collapsed.has(row.id) ? row.depth : Infinity
    return true
  })
}
