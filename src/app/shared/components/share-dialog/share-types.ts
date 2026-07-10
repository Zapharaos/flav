/** One existing user grant, normalized from the various *Share DTOs. */
export interface ShareEntry {
  userId: string;
  email?: string;
  name?: string;
  permission?: string;
}

/**
 * A user grant requested from the dialog. The same request creates a grant and
 * updates one — the server treats re-sharing an email as an update — so `update`
 * tells the caller this is a permission change on an existing recipient, which
 * should not announce itself as a fresh share.
 */
export interface ShareRequest {
  email: string;
  permission: string;
  update?: boolean;
}
