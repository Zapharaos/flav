import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, OnDestroy, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { DatePicker } from 'primeng/datepicker';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { Select } from 'primeng/select';
import { TableModule } from 'primeng/table';
import { Tag } from 'primeng/tag';
import { map, Observable, Subscription } from 'rxjs';

import { AuditService, EventsAuthEvent, EventsLoginCountryStats } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { WorldMapComponent } from '@shared/components/world-map/world-map.component';
import { countryName, flagUrl } from '@shared/utils/country';
import { parseUserAgent } from '@shared/utils/user-agent';

import { AUDIT_EVENT_TYPES, auditEventKey, auditFailed, auditSeverity, auditTypeKey } from './audit-events';

type AuditView = 'history' | 'assistants' | 'suspicious' | 'countries';

const PAGE_SIZE = 25;

/** Start (or end) of the picked local day, as an ISO instant. */
function dayBoundary(date: Date | null, end: boolean): string | undefined {
  if (!date) return undefined;
  const d = new Date(date);
  d.setHours(end ? 23 : 0, end ? 59 : 0, end ? 59 : 0, end ? 999 : 0);
  return d.toISOString();
}

/** Audit trail: history and changes of the AI assistants (filters, pagination), suspicious logins and logins by country. */
@Component({
  selector: 'app-admin-audit',
  imports: [
    DatePipe,
    FormsModule,
    TranslatePipe,
    ButtonModule,
    DatePicker,
    InputText,
    MultiSelect,
    Paginator,
    Select,
    TableModule,
    Tag,
    WorldMapComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './audit.component.html',
})
export class AdminAuditComponent implements OnDestroy {
  private readonly api = inject(AuditService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly translations = toSignal(this.translate.onLangChange);

  /** Query parameters, so that the views can be linked: ?view=assistants|suspicious|countries&user=<id>. */
  readonly view = input<AuditView, string | undefined>('history', {
    transform: (v) => (v === 'assistants' || v === 'suspicious' || v === 'countries' ? v : 'history'),
  });
  readonly user = input<string>();

  protected readonly pageSize = PAGE_SIZE;
  protected readonly views: { id: AuditView; icon: string }[] = [
    { id: 'history', icon: 'pi pi-history' },
    { id: 'assistants', icon: 'pi pi-sparkles' },
    { id: 'suspicious', icon: 'pi pi-exclamation-triangle' },
    { id: 'countries', icon: 'pi pi-globe' },
  ];
  protected readonly lang = inject(LanguageService).current;

  /** The views listing the audit trail itself. */
  protected readonly isTrail = computed(() => this.view() === 'history' || this.view() === 'assistants');

  protected readonly loading = signal(true);
  protected readonly items = signal<EventsAuthEvent[]>([]);
  protected readonly total = signal(0);
  protected readonly countries = signal<EventsLoginCountryStats[]>([]);

  protected readonly page = signal(1);
  protected readonly search = signal('');
  protected readonly types = signal<string[]>([]);
  protected readonly status = signal<'success' | 'failure' | null>(null);
  protected readonly from = signal<Date | null>(null);
  protected readonly to = signal<Date | null>(null);

  protected readonly typeOptions = computed(() => {
    this.translations();
    return AUDIT_EVENT_TYPES.map((value) => ({ value, label: this.translate.instant(auditTypeKey(value)) }));
  });
  protected readonly statusOptions = computed(() => {
    this.translations();
    return ['success', 'failure'].map((value) => ({
      value,
      label: this.translate.instant(`admin.audit.status.${value}`),
    }));
  });
  protected readonly countryCodes = computed(() => this.countries().map((c) => c.countryCode ?? ''));
  protected readonly totals = computed(() => {
    const list = this.countries();
    return [
      { key: 'totalLogins', value: list.reduce((n, c) => n + (c.count ?? 0), 0) },
      { key: 'totalSuspicious', value: list.reduce((n, c) => n + (c.suspiciousCount ?? 0), 0) },
      { key: 'totalCountries', value: list.length },
    ];
  });
  private readonly maxCount = computed(() => Math.max(...this.countries().map((c) => c.count ?? 0), 1));

  protected readonly eventKey = auditEventKey;
  protected readonly severity = auditSeverity;
  protected readonly failed = auditFailed;
  protected readonly flag = flagUrl;

  private request?: Subscription;

  constructor() {
    // Reloads whenever the view, a filter or the page changes.
    effect(() => this.load());
  }

  ngOnDestroy(): void {
    this.request?.unsubscribe();
  }

  /** Changes a filter and goes back to the first page. */
  protected filter(apply: () => void): void {
    apply();
    this.page.set(1);
  }

  protected goTo(view: AuditView, user: string | null = this.user() ?? null): void {
    this.page.set(1);
    void this.router.navigate(['/admin/audit'], {
      queryParams: { view: view === 'history' ? undefined : view, user },
    });
  }

  protected onPage(state: PaginatorState): void {
    this.page.set((state.page ?? 0) + 1);
  }

  protected resource(e: EventsAuthEvent): string {
    return e.resourceType ? e.resourceType + (e.resourceId ? ':' + e.resourceId.slice(0, 8) : '') : '';
  }

  protected country(code: string | undefined): string {
    return countryName(code, this.lang()) || '-';
  }

  protected device(ua: string | undefined): string {
    const { browser, os } = parseUserAgent(ua);
    return [browser, os].filter(Boolean).join(' · ') || '-';
  }

  protected share(count: number): number {
    return Math.round((count / this.maxCount()) * 100);
  }

  private load(): void {
    const from = dayBoundary(this.from(), false);
    const to = dayBoundary(this.to(), true);
    switch (this.view()) {
      case 'history':
      case 'assistants': {
        const assistants = this.view() === 'assistants';
        return this.run(
          this.api.listAuditEventsAdmin(
            this.user(),
            this.search().trim() || undefined,
            this.status() ?? undefined,
            assistants ? 'mcp' : 'app',
            (!assistants && this.types().join(',')) || undefined,
            from,
            to,
            this.page(),
            PAGE_SIZE,
          ),
          (res) => this.setPage(res.items, res.total),
        );
      }
      case 'suspicious':
        return this.run(
          this.api.listSuspiciousLoginsAdmin(from, to, this.page(), PAGE_SIZE).pipe(
            map((res) => ({
              total: res.total,
              items: (res.items ?? []).map((s): EventsAuthEvent => ({
                id: s.eventId,
                userID: s.userId,
                userEmail: s.userEmail,
                userName: [s.userFirstName, s.userLastName].filter(Boolean).join(' '),
                countryCode: s.countryCode,
                userAgent: s.userAgent,
                occurredAt: s.occurredAt,
              })),
            })),
          ),
          (res) => this.setPage(res.items, res.total),
        );
      case 'countries':
        return this.run(this.api.getLoginCountryStatsAdmin(this.user()), (list) => this.countries.set(list ?? []));
    }
  }

  private setPage(items: EventsAuthEvent[] = [], total = 0): void {
    this.items.set(items);
    this.total.set(total);
  }

  private run<T>(call: Observable<T>, done: (value: T) => void): void {
    this.request?.unsubscribe(); // a slow answer must not replace a newer one
    this.loading.set(true);
    this.request = call.subscribe({
      next: (value) => {
        done(value);
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        this.setPage();
        this.countries.set([]);
        this.loading.set(false);
        this.messages.add({
          severity: 'error',
          summary: this.translate.instant('toast.error'),
          detail: apiErrorMessage(this.translate, err),
        });
      },
    });
  }
}
