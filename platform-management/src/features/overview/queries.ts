import { useQuery } from "@tanstack/react-query";
import { adminApi } from "@/lib/api";
import { adminKeys } from "@/lib/queryKeys";
import type { PlatformOverview } from "@/lib/types";

export function usePlatformOverview() {
  return useQuery({
    queryKey: adminKeys.overview(),
    queryFn: ({ signal }) => adminApi<PlatformOverview>("/overview", { signal }),
  });
}
