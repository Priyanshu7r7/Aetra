import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { ApiService } from './api.service';

export type DealVisibilityMode = 'open' | 'team_private';

export interface FirmAccessPolicy {
  deal_visibility_mode: DealVisibilityMode;
  hide_costs_from_employees: boolean;
  can_manage_policy: boolean;
  can_manage_team: boolean;
  can_view_costs: boolean;
}

export interface AssignableOwner {
  id: number;
  name: string;
  email: string;
  role: string;
}

export interface AssignableOwnersResponse {
  current_owner_user_id: number;
  owners: AssignableOwner[];
}

export interface ReassignDealResponse {
  deal_id: number;
  owner_user_id: number;
  owner_name: string;
  owner_role?: string;
  owner_manager_name?: string;
  previous_name: string;
}

export interface TeamSummaryMember {
  id: number;
  name: string;
  email: string;
  role: string;
  desk?: string;
  manager_id?: number | null;
  manager_name?: string;
  team_size: number;
  lead_count: number;
  deal_count: number;
}

@Injectable({ providedIn: 'root' })
export class AccessControlService {
  constructor(private http: HttpClient, private api: ApiService) {}

  getAccessPolicy(): Observable<FirmAccessPolicy> {
    return this.http.get<FirmAccessPolicy>(`${this.api.apiUrl}/firm/access-policy`);
  }

  updateAccessPolicy(payload: {
    deal_visibility_mode: DealVisibilityMode;
    hide_costs_from_employees: boolean;
  }): Observable<FirmAccessPolicy> {
    return this.http.put<FirmAccessPolicy>(`${this.api.apiUrl}/firm/access-policy`, payload);
  }

  getAssignableOwners(dealId: number | string): Observable<AssignableOwnersResponse> {
    return this.http.get<AssignableOwnersResponse>(`${this.api.apiUrl}/leads/products/${dealId}/assignable-owners`);
  }

  getAssignableUsers(): Observable<AssignableOwner[]> {
    return this.http.get<AssignableOwner[]>(`${this.api.apiUrl}/users/assignable`);
  }

  getTeamSummary(): Observable<TeamSummaryMember[]> {
    return this.http.get<TeamSummaryMember[]>(`${this.api.apiUrl}/users/my-team-summary`);
  }

  reassignDealOwner(dealId: number | string, ownerUserId: number, reason: string): Observable<ReassignDealResponse> {
    return this.http.put<ReassignDealResponse>(`${this.api.apiUrl}/leads/products/${dealId}/owner`, {
      owner_user_id: ownerUserId,
      reason
    });
  }

  reassignLeadOwner(leadId: number | string, ownerUserId: number): Observable<{ lead_id: number; owner_user_id: number; owner_name: string; owner_role?: string; owner_manager_name?: string }> {
    return this.http.patch<{ lead_id: number; owner_user_id: number; owner_name: string; owner_role?: string; owner_manager_name?: string }>(`${this.api.apiUrl}/leads/${leadId}/owner`, {
      owner_user_id: ownerUserId
    });
  }

  reassignAndDeactivateUser(userId: number, targetUserId: number): Observable<{ deactivated_user_id: number; reassigned_to_id: number; leads_moved: number; deals_moved: number }> {
    return this.http.post<{ deactivated_user_id: number; reassigned_to_id: number; leads_moved: number; deals_moved: number }>(`${this.api.apiUrl}/users/${userId}/reassign-and-deactivate`, {
      target_user_id: targetUserId
    });
  }

  updateUserManager(userId: number, managerId: number | null): Observable<{ user_id: number; user_name: string; previous_manager_id?: number | null; manager_id?: number | null; manager_name?: string }> {
    return this.http.put<{ user_id: number; user_name: string; previous_manager_id?: number | null; manager_id?: number | null; manager_name?: string }>(`${this.api.apiUrl}/users/${userId}/manager`, {
      manager_id: managerId
    });
  }
}
