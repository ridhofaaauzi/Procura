export interface Member {
  membership_id: string;
  user_id: string;
  email: string;
  full_name: string;
  role: string;
  status: string;
}

export interface Role {
  id: string;
  code: string;
  name: string;
  is_system: boolean;
  permissions: string[];
}

export interface PermissionCatalogItem {
  code: string;
  description: string;
}

export interface MemberPermissionOverride {
  permission: string;
  effect: "grant" | "deny";
}

export interface MemberPermissionsDetail {
  role: string;
  effective: string[];
  overrides: MemberPermissionOverride[];
}
