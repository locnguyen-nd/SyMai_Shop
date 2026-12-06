export interface ReconcileRow { metric: string; source: number; imported: number }
/** Chênh lệch đối soát (nhập − nguồn); 0 = khớp. */
export const diff = (r: ReconcileRow) => r.imported - r.source
export const mismatches = (rows: ReconcileRow[]) => rows.filter((r) => diff(r) !== 0)
