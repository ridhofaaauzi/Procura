import { ApiError } from "./api";

// Ulangi hanya untuk gangguan sementara (jaringan, timeout, 5xx). Error 4xx berarti permintaannya salah
// atau tidak berhak, sehingga mengulang tidak ada gunanya.
export function shouldRetry(count: number, err: unknown): boolean {
  if (count >= 1) return false;
  if (!(err instanceof ApiError)) return false;
  return err.status === 0 || err.status >= 500;
}
