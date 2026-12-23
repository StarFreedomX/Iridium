import { type QueryClient } from "@tanstack/react-query";
import { apiOf } from "./api/client";
import type { Agent } from "./api/types.gen";

export type Action = "check" | "install" | "upgrade" | "reinstall" | "uninstall" | "addon-install" | "addon-upgrade" | "addon-remove";

export interface Addon {
  id: string;
  package: string;
  installed?: boolean;
  version?: string;
  newer?: string;
  other?: string;
}

export interface Program {
  agent: Agent;
  source: string;
  path?: string;
  version?: string;
  latest?: string;
  actions: Action[] | null;
  addons?: Addon[];
  running?: Action | "detect";
  idle: number;
  busy: number;
  changed?: number;
  error?: string;
  log?: ("registry" | "preflight" | "execute" | "verify" | "done" | "failed")[];
}

export const programsPath = "/v1/internal/harness";
export const programsQ = { queryKey: ["harness"], staleTime: 5000, queryFn: ({ client }: { client: QueryClient }) => apiOf(client).get<Program[]>(programsPath) };
