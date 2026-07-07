import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';

import { PlanningShoppingList, ShoppingListsService } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';

@Component({
  selector: 'app-shopping-lists-list',
  imports: [ReactiveFormsModule, RouterLink, TranslatePipe, ButtonModule, Dialog, InputText, Textarea, CardSkeletonComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shopping-lists-list.component.html',
})
export class ShoppingListsListComponent implements OnInit {
  private readonly api = inject(ShoppingListsService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly language = inject(LanguageService);

  protected readonly lists = signal<PlanningShoppingList[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);
  /** Active vs archived tab; archived lists are a disjoint set fetched with ?archived=true. */
  protected readonly archived = signal(false);

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
  });

  ngOnInit(): void {
    this.load();
  }

  protected openCreate(): void {
    this.form.reset({ name: this.defaultName(), description: '' });
    this.dialogOpen.set(true);
  }

  /** Locale-aware default like "Liste de courses du 7 juillet 2026". */
  private defaultName(): string {
    const date = new Date().toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
    });
    return this.translate.instant('shoppingLists.defaultName', { date });
  }

  protected open(l: PlanningShoppingList): void {
    if (l.id) {
      void this.router.navigate(['/app/shopping-lists', l.id]);
    }
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    const { name, description } = this.form.getRawValue();
    this.api.createShoppingList({ name, description: description || undefined }).subscribe({
      next: (l) => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        void this.router.navigate(['/app/shopping-lists', l.id]);
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  protected onTabChange(archived: boolean): void {
    this.archived.set(archived);
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.api.listShoppingLists(this.archived()).subscribe({
      next: (l) => {
        this.lists.set(l);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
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
