import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse } from '../../types/api-response';
import {
  GeoJsonFeatureCollection,
  HeatmapCoordinateList,
  HeatmapTrack,
  Statistics,
  StatisticsInsights,
  StatisticsParams,
} from '../../types/statistics';
import { ClimbRecordEntry, DistanceRecordEntry, Totals, WorkoutRecord } from '../../types/workout';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class StatisticsApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  public getTotals(handle?: string): Observable<APIResponse<Totals[]>> {
    return this.http.get<APIResponse<Totals[]>>(`${this.baseUrl}/totals`, {
      params: buildHttpParams({ handle }),
    });
  }

  public getRecords(handle?: string): Observable<APIResponse<WorkoutRecord[]>> {
    return this.http.get<APIResponse<WorkoutRecord[]>>(`${this.baseUrl}/records`, {
      params: buildHttpParams({ handle }),
    });
  }

  public getDistanceRecordRanking(params: {
    workout_type: string;
    label: string;
    handle?: string;
    start?: string;
    end?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<DistanceRecordEntry>> {
    return this.http.get<PaginatedAPIResponse<DistanceRecordEntry>>(
      `${this.baseUrl}/records/ranking`,
      {
        params: buildHttpParams({
          workout_type: params.workout_type,
          label: params.label,
          start: params.start,
          end: params.end,
          page: params.page,
          per_page: params.per_page,
          handle: params.handle,
        }),
      },
    );
  }

  public getClimbRanking(params: {
    workout_type: string;
    handle?: string;
    start?: string;
    end?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<ClimbRecordEntry>> {
    return this.http.get<PaginatedAPIResponse<ClimbRecordEntry>>(
      `${this.baseUrl}/records/climbs/ranking`,
      {
        params: buildHttpParams({
          workout_type: params.workout_type,
          start: params.start,
          end: params.end,
          page: params.page,
          per_page: params.per_page,
          handle: params.handle,
        }),
      },
    );
  }

  public getStatistics(params?: StatisticsParams): Observable<APIResponse<Statistics>> {
    return this.http.get<APIResponse<Statistics>>(`${this.baseUrl}/statistics`, {
      params: buildHttpParams({
        since: params?.since,
        per: params?.per,
        workout_type: params?.workout_type,
      }),
    });
  }

  public getStatisticsInsights(params?: {
    since?: string;
    workout_type?: string;
  }): Observable<APIResponse<StatisticsInsights>> {
    return this.http.get<APIResponse<StatisticsInsights>>(`${this.baseUrl}/statistics/insights`, {
      params: buildHttpParams({
        since: params?.since,
        workout_type: params?.workout_type,
      }),
    });
  }

  public getWorkoutsCoordinates(params?: {
    cellSize?: number;
    minLat?: number;
    minLng?: number;
    maxLat?: number;
    maxLng?: number;
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<HeatmapCoordinateList>> {
    return this.http.get<APIResponse<HeatmapCoordinateList>>(
      `${this.baseUrl}/workouts/coordinates`,
      {
        params: buildHttpParams({
          cell_size: params?.cellSize,
          min_lat: params?.minLat,
          min_lng: params?.minLng,
          max_lat: params?.maxLat,
          max_lng: params?.maxLng,
          type: params?.type,
          sub_type: params?.sub_type,
          since: params?.since,
          include_indoor: params?.include_indoor,
        }),
      },
    );
  }

  public getWorkoutsCenters(params?: {
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<GeoJsonFeatureCollection>> {
    return this.http.get<APIResponse<GeoJsonFeatureCollection>>(
      `${this.baseUrl}/workouts/centers`,
      {
        params: buildHttpParams({
          type: params?.type,
          sub_type: params?.sub_type,
          since: params?.since,
          include_indoor: params?.include_indoor,
        }),
      },
    );
  }

  public getWorkoutTracks(params?: {
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<HeatmapTrack[]>> {
    return this.http.get<APIResponse<HeatmapTrack[]>>(`${this.baseUrl}/workouts/tracks`, {
      params: buildHttpParams({
        type: params?.type,
        sub_type: params?.sub_type,
        since: params?.since,
        include_indoor: params?.include_indoor,
      }),
    });
  }
}
