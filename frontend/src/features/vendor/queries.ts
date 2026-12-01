import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Page, Vendor } from "@/lib/types";

export interface VendorFilter {
  status: string;
  q: string;
}

export const vendorKeys = {
  all: ["vendors"] as const,
  lists: () => [...vendorKeys.all, "list"] as const,
  list: (f: VendorFilter) => [...vendorKeys.lists(), f] as const,
  active: () => [...vendorKeys.all, "active"] as const,
};

export function useVendorList(filter: VendorFilter) {
  return useInfiniteQuery({
    queryKey: vendorKeys.list(filter),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      api<Page<Vendor>>("/vendors", { query: { status: filter.status, q: filter.q, limit: 50, cursor: pageParam }, signal }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

// Vendor aktif untuk dipilih pada quotation/PO (backend menolak vendor non-aktif).
export function useActiveVendors(enabled = true) {
  return useQuery({
    queryKey: vendorKeys.active(),
    queryFn: ({ signal }) => api<Page<Vendor>>("/vendors", { query: { status: "active", limit: 100 }, signal }),
    staleTime: 5 * 60_000,
    enabled,
  });
}

export interface VendorInput {
  name: string;
  tax_id: string;
  contact_name: string;
  email: string;
  phone: string;
  address: string;
  notes: string;
}

export function useCreateVendor() {
  const qc = useQueryClient();
  return useMutation({
    // field opsional kosong tidak dikirim saat membuat
    mutationFn: (input: VendorInput & { code: string }) => {
      const body: Record<string, string> = { code: input.code, name: input.name };
      for (const k of ["tax_id", "contact_name", "email", "phone", "address", "notes"] as const) if (input[k].trim()) body[k] = input[k].trim();
      return api<Vendor>("/vendors", { body });
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: vendorKeys.all }),
  });
}

export function useUpdateVendor(id: string) {
  const qc = useQueryClient();
  return useMutation({
    // string kosong mengosongkan field opsional di backend
    mutationFn: (input: VendorInput & { status: string }) => api<Vendor>(`/vendors/${id}`, { method: "PATCH", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: vendorKeys.all }),
  });
}
