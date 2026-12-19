import { createContext, useContext } from "react";
import type { UnavailableVault, VaultEntry } from "./types";

// The working vault: the default scope for the actions that need exactly one
// vault (opening today's journal, searching), now that the workspace reads all
// of them. "" is the launch vault — what every ?vault=-taking endpoint does
// with a missing parameter — so callers pass scope straight through without
// branching.
const storageKey = "track.vault-scope";

interface VaultScope {
  // The selected vault's registry name, "" for the launch vault.
  scope: string;
  setScope: (vault: string) => void;
  // The launch vault's registry name ("" when unregistered).
  activeName: string;
  vaults: VaultEntry[];
  unavailable: UnavailableVault[];
  isPending: boolean;
}

const VaultScopeContext = createContext<VaultScope>({
  scope: "",
  setScope: () => {},
  activeName: "",
  vaults: [],
  unavailable: [],
  isPending: false,
});

export function useVaultScope() {
  return useContext(VaultScopeContext);
}
