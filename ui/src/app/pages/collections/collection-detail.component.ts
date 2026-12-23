import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal, viewChild } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { Observable } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';

import {
  CollectionsService,
  RecipeCollectionsService,
  RecipesCollection,
  RecipesCollectionShare,
  RecipesListResult,
  RecipesRecipeWithRelations,
} from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade, RecipeQuery } from '@core/recipes';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { absoluteUrl } from '@shared/utils/url';
import { canEdit, isOwner } from '@shared/utils/permission';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';
import { RecipeListingComponent } from '../recipes/recipe-listing.component';

@Component({
  selector: 'app-collection-detail',
  imports: [
    CardMenuComponent,
    FamilySharesSelectComponent,
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Textarea,
    ShareDialogComponent,
    SourceBadgeComponent,
    RecipeListingComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './collection-detail.component.html',
})
export class CollectionDetailComponent implements OnInit {
  private readonly api = inject(RecipeCollectionsService);
  private readonly collectionsApi = inject(CollectionsService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  /** Absolute URL of this page, offered for copy / native share. */
  protected readonly shareUrl = computed(() => absoluteUrl('/app/collections/' + this.id()));

  /** Shared listing child, used to reload after a recipe is added/removed. */
  private readonly listing = viewChild(RecipeListingComponent);

  protected readonly collection = signal<RecipesCollection | null>(null);
  protected readonly pickerOpen = signal(false);
  protected readonly pickerResults = signal<RecipesRecipeWithRelations[]>([]);
  /** Ids of recipes currently in the collection, for the picker's "already added" mark. */
  protected readonly collectionRecipeIds = signal<Set<string>>(new Set());
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesCollectionShare[]>([]);
  protected readonly editOpen = signal(false);
  protected readonly saving = signal(false);

  protected readonly pickerSearch = new FormControl('', { nonNullable: true });

  /** Fetcher passed to the shared listing (the collection's recipes). */
  protected readonly fetchRecipes = (q: RecipeQuery): Observable<RecipesListResult> =>
    this.facade.collectionRecipes(this.id(), q);

  /** Edit dialog form (name / description; family grants live in a signal). */
  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
  });

  private readonly families = inject(FamiliesStore);
  /** Groups the collection is shared with; empty = private. */
  protected readonly editFamilyIds = signal<string[]>([]);

  /** Owner of the collection: mutations that require ownership (share/delete). An
   * empty permission means the access-scoped get returned the owner's own copy. */
  protected readonly owns = computed(() => {
    const c = this.collection();
    return !!c && (!c.permission || isOwner(c.permission)) && (c.source ?? 'mine') === 'mine';
  });
  /**
   * Family grants are the owner's call — an edit-permission recipient gets a 403.
   * Hide the selector and omit the field for everyone else.
   */
  protected readonly canShareFamilies = computed(
    () => this.owns() && this.families.families().length > 0,
  );

  // ── Family grants on the share dialog (per-group toggles) ─────────────────
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);

  private reloadFamilyShares(): void {
    this.collectionsApi.listCollectionFamilyShares(this.id()).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  /** Grant/revoke one group. Both endpoints are idempotent and return 204. */
  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(this.collectionsApi.shareCollectionWithFamily(this.id(), familyId));
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(this.collectionsApi.unshareCollectionFromFamily(this.id(), familyId));
  }

  private mutateFamilyShare(req: Observable<unknown>): void {
    this.familySharing.set(true);
    req.subscribe({
      next: () => {
        this.familySharing.set(false);
        this.reloadFamilyShares();
      },
      error: (err: ApiError) => {
        this.familySharing.set(false);
        this.error(err);
        this.reloadFamilyShares();
      },
    });
  }


  /** May mutate the collection's recipe set (owner or an 'edit' grant). */
  protected readonly mayEdit = computed(() => {
    const c = this.collection();
    return this.owns() || canEdit(c?.permission);
  });

  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.api.getCollection(this.id()).subscribe((c) => this.collection.set(c));
    this.loadCollectionRecipeIds();
    this.pickerSearch.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.searchRecipes());
  }

  protected inCollection(recipeId?: string): boolean {
    return !!recipeId && this.collectionRecipeIds().has(recipeId);
  }

  protected openPicker(): void {
    this.pickerOpen.set(true);
    this.searchRecipes();
  }

  protected addRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    const rid = r.id;
    this.api.addRecipeToCollection(this.id(), rid).subscribe({
      next: () => {
        this.collectionRecipeIds.update((s) => new Set(s).add(rid));
        this.listing()?.reload();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected removeRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    const rid = r.id;
    this.api.removeRecipeFromCollection(this.id(), rid).subscribe({
      next: () => {
        this.collectionRecipeIds.update((s) => {
          const next = new Set(s);
          next.delete(rid);
          return next;
        });
        this.listing()?.reload();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** The owner's actions, behind the three dots on a phone. */
  protected menuItems(): CardMenuItem[] {
    return [
      { label: this.translate.instant('common.edit'), icon: 'pi-pencil', action: () => this.openEdit() },
      { label: this.translate.instant('share.title'), icon: 'pi-share-alt', action: () => this.openShare() },
      {
        label: this.translate.instant('common.delete'),
        icon: 'pi-trash',
        danger: true,
        separatorBefore: true,
        action: () => this.confirmDelete(),
      },
    ];
  }

  protected openShare(): void {
    this.reloadFamilyShares();
    this.shareOpen.set(true);
    this.api.listCollectionShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api
      .shareCollection(this.id(), { email: req.email, permission: req.permission })
      .subscribe({
        next: () => {
          this.sharing.set(false);
          // A permission change is not a new share — stay quiet.
          if (!req.update) {
            this.toast('share.shared');
          }
          this.api.listCollectionShares(this.id()).subscribe((s) => this.shares.set(s));
        },
        error: (err: ApiError) => {
          this.sharing.set(false);
          this.error(err);
        },
      });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareCollection(this.id(), userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listCollectionShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Open the edit dialog, seeded from the loaded collection. */
  protected openEdit(): void {
    const c = this.collection();
    this.form.reset({
      name: c?.name ?? '',
      description: c?.description ?? '',
    });
    this.editFamilyIds.set(c?.familyIds ?? []);
    this.editOpen.set(true);
  }

  protected saveEdit(): void {
    if (this.form.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    const { name, description } = this.form.getRawValue();
    this.api
      .updateCollection(this.id(), {
        name,
        description: description || undefined,
        // Omitted for non-owners: the backend 403s, and [] would revoke every grant.
        ...(this.canShareFamilies() ? { familyIds: this.editFamilyIds() } : {}),
      })
      .subscribe({
        next: (c) => {
          this.saving.set(false);
          this.editOpen.set(false);
          this.collection.set(c);
          this.toast('collections.updated');
        },
        error: (err: ApiError) => {
          this.saving.set(false);
          this.error(err);
        },
      });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('collections.deleteConfirmHeader'),
      message: this.translate.instant('collections.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => this.doDelete(),
    });
  }

  private doDelete(): void {
    this.api.deleteCollection(this.id()).subscribe({
      next: () => {
        this.toast('collections.deleted');
        void this.router.navigate(['/app/collections']);
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Load the collection's recipe ids (for the picker's "already added" indicator). */
  private loadCollectionRecipeIds(): void {
    this.facade.collectionRecipes(this.id(), { limit: 500 }).subscribe((res) => {
      this.collectionRecipeIds.set(new Set((res.items ?? []).map((r) => r.id!).filter(Boolean)));
    });
  }

  private searchRecipes(): void {
    this.facade
      .list({ q: this.pickerSearch.value.trim() || undefined, limit: 20 })
      .subscribe((res) => this.pickerResults.set(res.items ?? []));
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
