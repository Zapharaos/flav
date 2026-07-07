import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { InputText } from 'primeng/inputtext';
import { ButtonModule } from 'primeng/button';
import { Select } from 'primeng/select';
import { PaginatorModule, PaginatorState } from 'primeng/paginator';

import { PermissionsPermission, RolesRole, UsersUser } from '@core/api';
import { AdminApiService, PERM } from '@core/admin';
import { ApiError, AuthService } from '@core/auth';
import { FormDetailSkeletonComponent } from '@shared/components/form-detail-skeleton/form-detail-skeleton.component';

@Component({
  selector: 'app-admin-role-detail',
  imports: [FormsModule, ReactiveFormsModule, RouterLink, TranslatePipe, InputText, ButtonModule, Select, PaginatorModule, FormDetailSkeletonComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './role-detail.component.html',
})
export class RoleDetailComponent implements OnInit {
  private readonly api = inject(AdminApiService);
  private readonly auth = inject(AuthService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  readonly id = input.required<string>();

  protected readonly canUpdate = this.auth.hasPermission(PERM.roles.update);
  protected readonly canPermsList = this.auth.hasPermission(PERM.roles.permissionsList);
  protected readonly canPermsUpdate = this.auth.hasPermission(PERM.roles.permissionsUpdate);
  protected readonly canUsersList = this.auth.hasPermission(PERM.roles.usersList);
  protected readonly canUsersAdd = this.auth.hasPermission(PERM.roles.usersUpdate);
  protected readonly canUsersRemove = this.auth.hasPermission(PERM.roles.usersDelete);

  protected readonly loading = signal(true);
  protected readonly allPermissions = signal<PermissionsPermission[]>([]);
  protected readonly selectedPermIds = signal<Set<string>>(new Set());
  protected readonly members = signal<UsersUser[]>([]);
  private readonly allUsers = signal<UsersUser[]>([]);
  protected selectedUserId: string | null = null;

  /** Client-side filter over the (fully loaded) permission list. */
  protected readonly permSearch = signal('');
  protected readonly filteredPermissions = computed(() => {
    const q = this.permSearch().trim().toLowerCase();
    const all = this.allPermissions();
    if (!q) {
      return all;
    }
    return all.filter(
      (p) =>
        (p.value ?? '').toLowerCase().includes(q) ||
        (p.description ?? '').toLowerCase().includes(q),
    );
  });

  /** Client-side search + pagination for the members list. */
  protected readonly memberSearch = signal('');
  protected readonly memberRows = 10;
  protected readonly memberFirst = signal(0);
  protected readonly filteredMembers = computed(() => {
    const q = this.memberSearch().trim().toLowerCase();
    const all = this.members();
    if (!q) {
      return all;
    }
    return all.filter(
      (m) =>
        `${m.firstName ?? ''} ${m.lastName ?? ''}`.toLowerCase().includes(q) ||
        (m.email ?? '').toLowerCase().includes(q),
    );
  });
  protected readonly pagedMembers = computed(() =>
    this.filteredMembers().slice(this.memberFirst(), this.memberFirst() + this.memberRows),
  );

  protected onMemberSearch(q: string): void {
    this.memberSearch.set(q);
    this.memberFirst.set(0);
  }

  protected readonly savingInfo = signal(false);
  protected readonly savingPerms = signal(false);
  protected readonly adding = signal(false);
  protected readonly removingId = signal<string | null>(null);

  /** Users not already members, formatted for the add-select. */
  protected readonly candidates = computed(() => {
    const memberIds = new Set(this.members().map((m) => m.id));
    return this.allUsers()
      .filter((u) => u.id && !memberIds.has(u.id))
      .map((u) => ({ id: u.id, label: `${u.firstName} ${u.lastName} · ${u.email}` }));
  });

  protected readonly infoForm = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    isAddedByDefault: new FormControl(false, { nonNullable: true }),
  });

  ngOnInit(): void {
    const id = this.id();
    this.api.getRole(id).subscribe({
      next: (role) => {
        this.patchInfo(role);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
    if (this.canPermsList) {
      this.api.listPermissions().subscribe((perms) => this.allPermissions.set(perms));
      this.api.getRolePermissions(id).subscribe((perms) =>
        this.selectedPermIds.set(new Set(perms.map((p) => p.id).filter((x): x is string => !!x))),
      );
    }
    if (this.canUsersList) {
      this.loadMembers();
      if (this.canUsersAdd) {
        this.api.listUsers().subscribe((users) => this.allUsers.set(users));
      }
    }
  }

  protected togglePerm(perm: PermissionsPermission): void {
    if (!perm.id) return;
    const next = new Set(this.selectedPermIds());
    next.has(perm.id) ? next.delete(perm.id) : next.add(perm.id);
    this.selectedPermIds.set(next);
  }

  protected saveInfo(): void {
    if (this.infoForm.invalid || this.savingInfo()) return;
    this.savingInfo.set(true);
    this.api.updateRole(this.id(), this.infoForm.getRawValue()).subscribe({
      next: (role) => { this.savingInfo.set(false); this.patchInfo(role); this.toast('admin.roles.updated'); },
      error: (err: ApiError) => { this.savingInfo.set(false); this.error(err); },
    });
  }

  protected savePerms(): void {
    this.savingPerms.set(true);
    this.api.setRolePermissions(this.id(), [...this.selectedPermIds()]).subscribe({
      next: () => { this.savingPerms.set(false); this.toast('admin.roles.permissionsSaved'); },
      error: (err: ApiError) => { this.savingPerms.set(false); this.error(err); },
    });
  }

  protected addMember(): void {
    const userId = this.selectedUserId;
    if (!userId || this.adding()) return;
    this.adding.set(true);
    this.api.addRoleUsers(this.id(), [userId]).subscribe({
      next: () => { this.adding.set(false); this.selectedUserId = null; this.toast('admin.roles.memberAdded'); this.loadMembers(); },
      error: (err: ApiError) => { this.adding.set(false); this.error(err); },
    });
  }

  protected onMemberPage(e: PaginatorState): void {
    this.memberFirst.set(e.first ?? 0);
  }

  protected removeMember(member: UsersUser): void {
    if (!member.id) return;
    this.removingId.set(member.id);
    this.api.removeRoleUsers(this.id(), [member.id]).subscribe({
      next: () => { this.removingId.set(null); this.toast('admin.roles.memberRemoved'); this.loadMembers(); },
      error: (err: ApiError) => { this.removingId.set(null); this.error(err); },
    });
  }

  private patchInfo(role: RolesRole): void {
    this.infoForm.setValue({ name: role.name ?? '', isAddedByDefault: !!role.isAddedByDefault });
    this.infoForm.markAsPristine();
  }

  private loadMembers(): void {
    this.api.getRoleUsers(this.id()).subscribe((users) => {
      this.members.set(users);
      // Keep the current page valid after add/remove shrinks the list.
      if (this.memberFirst() >= users.length) {
        this.memberFirst.set(0);
      }
    });
  }

  private toast(key: string): void {
    this.messages.add({ severity: 'success', summary: this.translate.instant('toast.success'), detail: this.translate.instant(key) });
  }
  private error(err: ApiError): void {
    this.messages.add({ severity: 'error', summary: this.translate.instant('toast.error'), detail: err.code || this.translate.instant('errors.generic') });
  }
}
