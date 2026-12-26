import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import { Equipment } from '../../types/equipment';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class EquipmentApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  public getEquipment(params?: PaginationParams): Observable<PaginatedAPIResponse<Equipment>> {
    return this.http.get<PaginatedAPIResponse<Equipment>>(`${this.baseUrl}/equipment`, {
      params: buildHttpParams({ page: params?.page, per_page: params?.per_page }),
    });
  }

  public getEquipmentById(id: number): Observable<APIResponse<Equipment>> {
    return this.http.get<APIResponse<Equipment>>(`${this.baseUrl}/equipment/${id}`);
  }

  public createEquipment(equipment: Partial<Equipment>): Observable<APIResponse<Equipment>> {
    return this.http.post<APIResponse<Equipment>>(`${this.baseUrl}/equipment`, equipment);
  }

  public updateEquipment(
    id: number,
    equipment: Partial<Equipment>,
  ): Observable<APIResponse<Equipment>> {
    return this.http.put<APIResponse<Equipment>>(`${this.baseUrl}/equipment/${id}`, equipment);
  }

  public deleteEquipment(id: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/equipment/${id}`);
  }
}
