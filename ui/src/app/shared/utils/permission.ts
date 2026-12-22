/** Effective permission strengths returned on shared resources. */
export type EffectivePermission = 'read' | 'edit' | 'owner';

/** Whether the viewer may mutate a resource (edit grant or ownership). */
export function canEdit(permission: string | undefined | null): boolean {
  return permission === 'edit' || permission === 'owner';
}

/** Whether the viewer owns the resource. */
export function isOwner(permission: string | undefined | null): boolean {
  return permission === 'owner';
}
