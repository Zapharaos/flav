import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

import {
  FamilyFamilyGroupDetail,
  FamilyFamilyInvitation,
  FamilyFamilyMember,
  FamilyService as FamilyApi,
} from '@core/api';

/**
 * Thin facade over the generated {@link FamilyApi}. Wraps the request-body shapes
 * ({ name } / { email } / { role }) so callers pass plain values, and exposes the
 * body observables the family page consumes.
 */
@Injectable({ providedIn: 'root' })
export class FamilyFacade {
  private readonly api = inject(FamilyApi);

  /** Current user's family group with members + pending invitations (404 when none). */
  getMyFamily(): Observable<FamilyFamilyGroupDetail> {
    return this.api.getMyFamily();
  }

  createFamily(name: string): Observable<{ [key: string]: string }> {
    return this.api.createFamily({ name });
  }

  renameFamily(name: string): Observable<unknown> {
    return this.api.updateFamilyName({ name });
  }

  disbandFamily(): Observable<unknown> {
    return this.api.deleteFamily();
  }

  leaveFamily(): Observable<unknown> {
    return this.api.leaveFamily();
  }

  listMembers(): Observable<FamilyFamilyMember[]> {
    return this.api.listFamilyMembers();
  }

  removeMember(userId: string): Observable<unknown> {
    return this.api.removeFamilyMember(userId);
  }

  setMemberRole(userId: string, role: 'admin' | 'member'): Observable<unknown> {
    return this.api.promoteFamilyMember(userId, { role });
  }

  listInvitations(): Observable<FamilyFamilyInvitation[]> {
    return this.api.listFamilyInvitations();
  }

  invite(email: string): Observable<{ [key: string]: string }> {
    return this.api.inviteToFamily({ email });
  }

  cancelInvitation(id: string): Observable<unknown> {
    return this.api.cancelInvitation(id);
  }

  acceptInvitation(id: string): Observable<unknown> {
    return this.api.acceptInvitation(id);
  }

  declineInvitation(id: string): Observable<unknown> {
    return this.api.declineInvitation(id);
  }
}
