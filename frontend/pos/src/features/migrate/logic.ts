import type { Schemas } from '@symai/api'

type Run = Schemas['MigrationRun']

/** Lần chạy thử gần nhất đạt đối soát → mới cho nhập thật (server cũng chặn bằng 409). */
export const canImport = (runs: Run[] | undefined) => {
  const dry = [...(runs ?? [])].reverse().find((r) => r.step === 'dry_run')
  return !!dry && dry.status === 'SUCCEEDED' && (dry.reconciliation ?? []).length > 0 && (dry.reconciliation ?? []).every((c) => c.ok)
}
