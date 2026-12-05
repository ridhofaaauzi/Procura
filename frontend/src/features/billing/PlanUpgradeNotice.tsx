import { Link } from "react-router-dom";
import { Lock } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { PERM } from "@/lib/permissions";
import { useAuth } from "@/providers/auth";

interface Props {
  title: string;
  description: string;
  requiredPlan?: string;
}

// Penanda proaktif saat fitur terkunci oleh paket aktif organisasi; otorisasi final tetap ditegakkan backend.
export function PlanUpgradeNotice({ title, description, requiredPlan = "Growth" }: Props) {
  const { can } = useAuth();
  const canManageBilling = can(PERM.ORG_MANAGE);

  return (
    <div
      role="status"
      className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-300/80 bg-amber-50/70 px-4 py-3 text-sm dark:border-amber-800 dark:bg-amber-950/40"
    >
      <div className="flex items-start gap-2.5">
        <Lock className="mt-0.5 size-4 shrink-0 text-amber-700 dark:text-amber-300" aria-hidden="true" />
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-semibold text-amber-950 dark:text-amber-100">{title}</span>
            <Badge variant="outline" className="border-amber-400/80 text-[11px] text-amber-800 dark:border-amber-700 dark:text-amber-300">
              Paket {requiredPlan}
            </Badge>
          </div>
          <p className="mt-0.5 text-xs text-amber-900/85 dark:text-amber-200/80">
            {description}
            {!canManageBilling && " Hubungi Owner atau Admin organisasi untuk meningkatkan paket."}
          </p>
        </div>
      </div>
      {canManageBilling && (
        <Button asChild size="sm" variant="outline" className="border-amber-400 bg-background hover:bg-amber-100/70 dark:border-amber-700">
          <Link to="/billing">Upgrade Paket</Link>
        </Button>
      )}
    </div>
  );
}
