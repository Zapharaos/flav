import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { Observable, Subscription } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';
import { Skeleton } from 'primeng/skeleton';
import { Textarea } from 'primeng/textarea';

import { CollectionsService, DbutilsAuthor, RecipeCollectionsService, RecipesCollection, RecipesCollectionShare } from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthorFilterComponent } from '@shared/components/author-filter/author-filter.component';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { FamilyFilterComponent } from '@shared/components/family-filter/family-filter.component';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { VocabService } from '@shared/vocab/vocab.service';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { InfiniteScrollDirective } from '@shared/directives/infinite-scroll.directive';
import { absoluteUrl } from '@shared/utils/url';
import { canEdit, isOwner } from '@shared/utils/permission';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';

const PAGE_SIZE = 25;

@Component({
  selector: 'app-collections-list',
  imports: [
    ReactiveFormsModule,
    FormsModule,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Select,
    Skeleton,
    Textarea,
    RouterLink,
    RecipeCoverComponent,
    AuthorFilterComponent,
    CardMenuComponent,
    FamilyFilterComponent,
    FamilySharesSelectComponent,
    InfiniteScrollDirective,
    ShareDialogComponent,
    SourceBadgeComponent,
    SourceFilterComponent,
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './collections-list.component.html',
})
export class CollectionsListComponent implements OnInit {
  private readonly api = inject(RecipeCollectionsService);
  private readonly collectionsApi = inject(CollectionsService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly auth = inject(AuthService);
  protected readonly vocab = inject(VocabService);

  protected readonly collections = signal<RecipesCollection[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  protected readonly loadingMore = signal(false);
  protected readonly hasMore = computed(() => this.collections().length < this.total());

  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  protected readonly sharingFilter = signal<'private' | 'shared' | null>(null);
  protected readonly familyIdsFilter = signal<string[]>([]);
  protected readonly authorIdsFilter = signal<string[]>([]);
  protected readonly authorOptions = signal<DbutilsAuthor[]>([]);
  protected readonly hasFamilies = computed(() => this.families.families().length > 1);
  protected readonly search = new FormControl('', { nonNullable: true });

  /**
   * True when the source filter should be visible. Stays true once a shared
   * collection has been seen, even after applying a filter that hides them.
   */
  protected readonly hasSharedCollections = computed(
    () =>
      this.sourceFilter().length > 0 ||
      this.collections().some((c) => c.source === 'family' || c.source === 'shared'),
  );

  // ── Inline share dialog ──────────────────────────────────────────────────
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shareTarget = signal<RecipesCollection | null>(null);
  protected readonly shares = signal<RecipesCollectionShare[]>([]);
  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);
  protected readonly shareUrl = computed(() => {
    const id = this.shareTarget()?.id;
    return id ? absoluteUrl('/app/collections/' + id) : undefined;
  });

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
  });

  private readonly families = inject(FamiliesStore);
  private readonly familyIdsSel = signal<string[] | null>(null);
  protected readonly familyIdsValue = computed(() => this.familyIdsSel() ?? this.loadedFamilyIds());
  private readonly loadedFamilyIds = signal<string[]>([]);
  protected readonly editingOwned = signal(true);
  protected readonly canShareFamilies = computed(
    () => this.editingOwned() && this.families.families().length > 0,
  );
  private allFamilyIds(): string[] {
    return this.families
      .families()
      .map((f) => f.id)
      .filter((id): id is string => !!id);
  }
  protected onFormFamilyIdsChange(ids: string[]): void {
    this.familyIdsSel.set(ids);
  }
  protected readonly editingId = signal<string | null>(null);

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.load(false);
    this.api.listCollectionAuthors().subscribe((a) => this.authorOptions.set(a));
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.applyFilters());
  }

  protected onSourceChange(v: SourceFilterValue[]): void {
    this.sourceFilter.set(v);
    this.applyFilters();
  }

  protected onFamilyIdsChange(ids: string[]): void {
    this.familyIdsFilter.set(ids);
    this.applyFilters();
  }

  protected onAuthorIdsChange(ids: string[]): void {
    this.authorIdsFilter.set(ids);
    this.applyFilters();
  }

  /** Sharing supervision filter: null = all, 'private' = nobody sees, 'shared' = someone sees. */
  protected showFiltersOnPhone(): boolean {
    return (
      this.total() > 5 ||
      !!this.sharingFilter() ||
      !!(this.sourceFilter().length || this.familyIdsFilter().length || this.authorIdsFilter().length)
    );
  }

  protected onSharingChange(v: 'private' | 'shared' | null): void {
    this.sharingFilter.set(v);
    this.applyFilters();
  }

  /** Reset to page 1 and reload — also after mutations. */
  private applyFilters(): void {
    this.offset.set(0);
    this.load(false);
  }

  protected loadMore(): void {
    if (this.loading() || this.loadingMore() || !this.hasMore()) {
      return;
    }
    this.offset.update((o) => o + PAGE_SIZE);
    this.load(true);
  }

  private request?: Subscription;

  private load(append: boolean): void {
    // Drop the previous answer: it may arrive after this one.
    this.request?.unsubscribe();
    if (append) {
      this.loadingMore.set(true);
    } else {
      this.loadingMore.set(false);
      this.loading.set(true);
    }
    const source = this.sourceFilter().length ? this.sourceFilter().join(',') : undefined;
    const familyIds = this.familyIdsFilter().length ? this.familyIdsFilter().join(',') : undefined;
    const authorIds = this.authorIdsFilter().length ? this.authorIdsFilter().join(',') : undefined;
    const sharing = this.sharingFilter() ?? undefined;
    this.request = this.api
      .listCollections(source, this.search.value.trim() || undefined, familyIds, authorIds, sharing, PAGE_SIZE, this.offset())
      .subscribe({
        next: (res) => {
          const items = res.collections ?? [];
          this.collections.update((prev) => (append ? [...prev, ...items] : items));
          this.total.set(res.total ?? 0);
          this.loading.set(false);
          this.loadingMore.set(false);
        },
        error: () => {
          this.loading.set(false);
          this.loadingMore.set(false);
        },
      });
  }

  protected openCreate(): void {
    this.editingId.set(null);
    this.form.reset({ name: '', description: '' });
    this.editingOwned.set(true);
    this.familyIdsSel.set(null);
    this.loadedFamilyIds.set(this.allFamilyIds());
    this.dialogOpen.set(true);
  }

  protected openEditCollection(c: RecipesCollection): void {
    if (!c.id) {
      return;
    }
    this.editingId.set(c.id);
    this.form.reset({ name: c.name ?? '', description: c.description ?? '' });
    this.editingOwned.set((c.source ?? 'mine') === 'mine');
    this.familyIdsSel.set(null);
    this.loadedFamilyIds.set([]);
    if (this.editingOwned()) {
      this.collectionsApi.listCollectionFamilyShares(c.id).subscribe({
        next: (ids) => this.loadedFamilyIds.set(ids ?? []),
        error: () => {},
      });
    }
    this.dialogOpen.set(true);
  }

  protected open(c: RecipesCollection): void {
    if (c.id) {
      void this.router.navigate(['/app/collections', c.id]);
    }
  }

  private owns(c: RecipesCollection): boolean {
    return (c.source ?? 'mine') === 'mine' || isOwner(c.permission);
  }

  private mayEdit(c: RecipesCollection): boolean {
    return (c.source ?? 'mine') === 'mine' || canEdit(c.permission);
  }

  protected menuItems(c: RecipesCollection): CardMenuItem[] {
    const items: CardMenuItem[] = [
      { label: this.translate.instant('common.open'), icon: 'pi pi-arrow-up-right', action: () => this.open(c) },
    ];
    if (this.mayEdit(c)) {
      items.push({ label: this.translate.instant('common.edit'), icon: 'pi pi-pencil', action: () => this.openEditCollection(c) });
    }
    if (this.owns(c)) {
      items.push({ label: this.translate.instant('share.title'), icon: 'pi pi-share-alt', action: () => this.openShareDialog(c) });
    }
    if (this.owns(c)) {
      items.push({
        label: this.translate.instant('common.delete'),
        icon: 'pi pi-trash',
        danger: true,
        separatorBefore: true,
        action: () => this.confirmDelete(c),
      });
    }
    return items;
  }

  protected openShareDialog(c: RecipesCollection): void {
    if (!c.id) {
      return;
    }
    this.shareTarget.set(c);
    this.shares.set([]);
    this.shareFamilyIds.set([]);
    this.shareOpen.set(true);
    this.api.listCollectionShares(c.id).subscribe((s) => this.shares.set(s));
    this.reloadFamilyShares();
  }

  private reloadFamilyShares(): void {
    const id = this.shareTarget()?.id;
    if (!id) {
      return;
    }
    this.collectionsApi.listCollectionFamilyShares(id).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(this.collectionsApi.shareCollectionWithFamily(this.shareTarget()!.id!, familyId));
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(this.collectionsApi.unshareCollectionFromFamily(this.shareTarget()!.id!, familyId));
  }

  private mutateFamilyShare(req: Observable<unknown>): void {
    this.familySharing.set(true);
    req.subscribe({
      next: () => {
        this.familySharing.set(false);
        this.reloadFamilyShares();
        this.applyFilters();
      },
      error: (err: ApiError) => {
        this.familySharing.set(false);
        this.error(err);
        this.reloadFamilyShares();
      },
    });
  }

  protected doShare(req: ShareRequest): void {
    const c = this.shareTarget();
    if (!c?.id) {
      return;
    }
    this.sharing.set(true);
    this.api.shareCollection(c.id, { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        if (!req.update) {
          this.toast('share.shared');
        }
        this.api.listCollectionShares(c.id!).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    const c = this.shareTarget();
    if (!c?.id) {
      return;
    }
    this.api.unshareCollection(c.id, userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listCollectionShares(c.id!).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(c: RecipesCollection): void {
    if (!c.id) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('collections.deleteConfirmHeader'),
      message: this.translate.instant('collections.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteCollection(c.id!).subscribe({
          next: () => {
            this.toast('collections.deleted');
            this.applyFilters();
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    const { name, description } = this.form.getRawValue();
    const body = {
      name,
      description: description || undefined,
      ...(this.canShareFamilies() && this.familyIdsSel() !== null
        ? { familyIds: this.familyIdsSel()! }
        : {}),
    };
    const editId = this.editingId();
    if (editId) {
      this.api.updateCollection(editId, body).subscribe({
        next: () => {
          this.saving.set(false);
          this.dialogOpen.set(false);
          this.toast('collections.updated');
          this.applyFilters();
        },
        error: (err: ApiError) => {
          this.saving.set(false);
          this.error(err);
        },
      });
      return;
    }
    this.api.createCollection(body).subscribe({
      next: () => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        this.toast('collections.created');
        this.applyFilters();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  private toast(key: string): void {
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant(key),
    });
  }

  private error(err: ApiError): void {
    this.messages.add({
      severity: 'error',
      summary: this.translate.instant('toast.error'),
      detail: apiErrorMessage(this.translate, err),
    });
  }
}
