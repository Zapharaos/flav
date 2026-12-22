import { EventsAuthEvent, EventsEventType } from '@core/api';

/** Event types of the history. The changes of the AI assistants have their own view. */
export const AUDIT_EVENT_TYPES = Object.values(EventsEventType).filter((t) => t !== EventsEventType.EventMCPTool);

/** Translation key of an event type. */
export function auditTypeKey(type: string | undefined): string {
  return `admin.audit.types.${AUDIT_EVENT_TYPES.some((t) => t === type) ? type : 'other'}`;
}

/** Translation key of an event: what the AI assistant did, or its type. */
export function auditEventKey(e: EventsAuthEvent): string {
  const tool = e.metadata?.['mcpTool'];
  return tool ? `mcp.tools.${tool}` : auditTypeKey(e.eventType);
}

/** Tag color of an event. */
export function auditSeverity(e: EventsAuthEvent): 'success' | 'danger' | 'warn' | 'secondary' {
  if (e.eventType === 'login_suspicious') return 'warn';
  if (e.status === 'failure') return 'danger';
  return e.eventType === 'login_success' ? 'success' : 'secondary';
}

/** A refused or failed action, whose label alone would read as done. "Failed login" already says so. */
export function auditFailed(e: EventsAuthEvent): boolean {
  return e.status === 'failure' && e.eventType !== 'login_failure';
}
