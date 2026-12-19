import type { ReactNode } from "react";

import { useAuthStore } from "@/stores/auth";

interface PermissionProps {
  code: string | string[];
  children: ReactNode;
}

export function Permission({ code, children }: PermissionProps) {
  const allowed = useAuthStore((state) => state.can(code));
  return allowed ? children : null;
}
