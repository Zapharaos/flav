import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

import {
  FamilyFamilyGroupDetail,
  FamilyFamilyInvitation,
  FamilyFamilyMember,
  FamilyShareDefaults,
  FamilyService as FamilyApi,
} from '@core/api';

/**
 * Thin facade over the generated {@link FamilyApi}. Wraps the request-body shapes
 * ({ name } / { email } / { role }) so callers pass plain values, and exposes the
 * body observables the family pages consume.
 *
 * A user may belong to several groups, so every group-scoped call takes the
 * `groupId` it acts on. Invitation accept/decline are addressed by invitation id
 * alone — the invitee is not yet a member of the group.
 */
@Injectable({ providedIn: 'root' })
export class FamilyFacade {
  private readonly api = inject(FamilyApi);

  /** Every group the user belongs to, each with members + pending invitations. */
  listMyFamilies(): Observable<FamilyFamilyGroupDetail[]> {
    return this.api.listMyFamilies();
  }

  /** One group with members + pending invitations (404 when the user is not a member). */
  getFamily(groupId: string): Observable<FamilyFamilyGroupDetail> {
    return this.api.getFamily(groupId);
  }

  createFamily(name: string): Observable<{ [key: string]: string }> {
    return this.api.createFamily({ name });
  }

  renameFamily(groupId: string, name: string): Observable<unknown> {
    return this.api.updateFamilyName(groupId, { name });
  }

  disbandFamily(groupId: string): Observable<unknown> {
    return this.api.deleteFamily(groupId);
  }

  leaveFamily(groupId: string): Observable<unknown> {
    return this.api.leaveFamily(groupId);
  }

  /** What the user shares by default with the group; the other members keep their own choice. */
  setShareDefaults(groupId: string, defaults: FamilyShareDefaults): Observable<unknown> {
    return this.api.updateFamilyShareDefaults(groupId, defaults);
  }

  listMembers(groupId: string): Observable<FamilyFamilyMember[]> {
    return this.api.listFamilyMembers(groupId);
  }

  removeMember(groupId: string, userId: string): Observable<unknown> {
    return this.api.removeFamilyMember(groupId, userId);
  }

  setMemberRole(groupId: string, userId: string, role: 'admin' | 'member'): Observable<unknown> {
    return this.api.promoteFamilyMember(groupId, userId, { role });
  }

  listInvitations(groupId: string): Observable<FamilyFamilyInvitation[]> {
    return this.api.listFamilyInvitations(groupId);
  }

  invite(groupId: string, email: string): Observable<{ [key: string]: string }> {
    return this.api.inviteToFamily(groupId, { email });
  }

  cancelInvitation(groupId: string, id: string): Observable<unknown> {
    return this.api.cancelInvitation(groupId, id);
  }

  /** Raw avatar bytes; readable by any member. 404 when the group has no avatar. */
  downloadAvatar(groupId: string, size?: number): Observable<Blob> {
    return this.api.downloadFamilyAvatar(groupId, size);
  }

  /** Replace the group's avatar. Admin/owner only. */
  uploadAvatar(groupId: string, file: Blob): Observable<unknown> {
    return this.api.uploadFamilyAvatar(groupId, file);
  }

  /** Remove the group's avatar. Admin/owner only. */
  deleteAvatar(groupId: string): Observable<unknown> {
    return this.api.deleteFamilyAvatar(groupId);
  }

  acceptInvitation(id: string): Observable<unknown> {
    return this.api.acceptInvitation(id);
  }

  declineInvitation(id: string): Observable<unknown> {
    return this.api.declineInvitation(id);
  }
}
