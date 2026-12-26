import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import { Measurement } from '../../types/measurement';
import { API_BASE_URL, buildHttpParams } from './api-http';

export type MeasurementPayload = {
  date: string;
  weight?: number;
  height?: number;
  steps?: number;
  ftp?: number;
  resting_heart_rate?: number;
  max_heart_rate?: number;
};

@Injectable({
  providedIn: 'root',
})
export class MeasurementsApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  public getMeasurements(params?: PaginationParams): Observable<PaginatedAPIResponse<Measurement>> {
    return this.http.get<PaginatedAPIResponse<Measurement>>(`${this.baseUrl}/measurements`, {
      params: buildHttpParams({ page: params?.page, per_page: params?.per_page }),
    });
  }

  public createOrUpdateMeasurement(
    measurement: MeasurementPayload,
  ): Observable<APIResponse<Measurement>> {
    return this.http.post<APIResponse<Measurement>>(`${this.baseUrl}/measurements`, measurement);
  }

  public deleteMeasurement(date: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/measurements/${date}`);
  }
}
