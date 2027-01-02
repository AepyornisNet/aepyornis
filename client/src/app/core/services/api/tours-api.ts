import { inject, Service } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import { HeatmapTrack } from '../../types/statistics';
import { Tour, TourDetail, TourRequest, TourStatistics } from '../../types/tour';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Service()
export class ToursApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  public getTours(
    params?: PaginationParams & { search?: string },
  ): Observable<PaginatedAPIResponse<Tour>> {
    return this.http.get<PaginatedAPIResponse<Tour>>(`${this.baseUrl}/tours`, {
      params: buildHttpParams({
        page: params?.page,
        per_page: params?.per_page,
        search: params?.search,
      }),
    });
  }

  public getTour(id: number): Observable<TourDetail> {
    return this.http.get<TourDetail>(`${this.baseUrl}/tours/${id}`);
  }

  public createTour(tour: TourRequest): Observable<APIResponse<Tour>> {
    return this.http.post<APIResponse<Tour>>(`${this.baseUrl}/tours`, tour);
  }

  public updateTour(id: number, tour: TourRequest): Observable<APIResponse<Tour>> {
    return this.http.put<APIResponse<Tour>>(`${this.baseUrl}/tours/${id}`, tour);
  }

  public deleteTour(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(`${this.baseUrl}/tours/${id}`);
  }

  public getTourStatistics(): Observable<APIResponse<TourStatistics>> {
    return this.http.get<APIResponse<TourStatistics>>(`${this.baseUrl}/tours/statistics`);
  }

  public addTourWorkouts(
    tourId: number,
    workoutIds: number[],
  ): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/tours/${tourId}/workouts`,
      { workout_ids: workoutIds },
    );
  }

  public removeTourWorkouts(
    tourId: number,
    workoutIds: number[],
  ): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/tours/${tourId}/workouts/remove`,
      { workout_ids: workoutIds },
    );
  }

  public getTourStats(id: number): Observable<APIResponse<Tour['stats']>> {
    return this.http.get<APIResponse<Tour['stats']>>(`${this.baseUrl}/tours/${id}/stats`);
  }

  public getTourTracks(id: number): Observable<APIResponse<HeatmapTrack[]>> {
    return this.http.get<APIResponse<HeatmapTrack[]>>(`${this.baseUrl}/tours/${id}/tracks`);
  }
}
