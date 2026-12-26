import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import { Like } from '../../types/like';
import {
  RouteSegment,
  RouteSegmentDetail,
  RouteSegmentDifficulty,
  RouteSegmentFilterParams,
  RouteSegmentGeoJSON,
  RouteSegmentListParams,
  RouteSegmentMapParams,
  RouteSegmentMatch,
} from '../../types/route-segment';
import { WorkoutReply } from '../../types/workout';
import { API_BASE_URL, buildHttpParams, HttpParamValue } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class RouteSegmentsApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  private extractFilterParams(params?: RouteSegmentFilterParams): Record<string, HttpParamValue> {
    if (!params) {
      return {};
    }
    return {
      q: params.q,
      category: params.category,
      difficulty: params.difficulty,
      min_distance: params.min_distance,
      max_distance: params.max_distance,
      min_elevation_gain: params.min_elevation_gain,
      max_elevation_gain: params.max_elevation_gain,
      bidirectional: params.bidirectional,
      circular: params.circular,
      owner: params.owner,
      handle: params.handle,
      order_by: params.order_by,
      order_dir: params.order_dir,
    };
  }

  public getRouteSegments(
    params?: RouteSegmentListParams,
  ): Observable<PaginatedAPIResponse<RouteSegment>> {
    return this.http.get<PaginatedAPIResponse<RouteSegment>>(`${this.baseUrl}/route-segments`, {
      params: buildHttpParams({
        page: params?.page,
        per_page: params?.per_page,
        ...this.extractFilterParams(params),
      }),
    });
  }

  public getRouteSegmentsMap(
    params?: RouteSegmentMapParams,
  ): Observable<APIResponse<RouteSegmentGeoJSON>> {
    return this.http.get<APIResponse<RouteSegmentGeoJSON>>(`${this.baseUrl}/route-segments/map`, {
      params: buildHttpParams({
        min_lat: params?.min_lat,
        min_lng: params?.min_lng,
        max_lat: params?.max_lat,
        max_lng: params?.max_lng,
        zoom: params?.zoom,
        ...this.extractFilterParams(params),
      }),
    });
  }

  public getRouteSegment(id: number | string): Observable<APIResponse<RouteSegmentDetail>> {
    return this.http.get<APIResponse<RouteSegmentDetail>>(`${this.baseUrl}/route-segments/${id}`);
  }

  public createRouteSegment(formData: FormData): Observable<APIResponse<RouteSegment[]>> {
    return this.http.post<APIResponse<RouteSegment[]>>(`${this.baseUrl}/route-segments`, formData);
  }

  public createRouteSegmentFromWorkout(
    workoutId: number,
    params: {
      name: string;
      start: number;
      end: number;
      category?: string;
      visibility?: 'public' | 'followers' | '' | 'private';
      description?: string;
      difficulty?: RouteSegmentDifficulty;
      notes?: string;
      bidirectional?: boolean;
      circular?: boolean;
    },
  ): Observable<APIResponse<RouteSegmentDetail>> {
    return this.http.post<APIResponse<RouteSegmentDetail>>(
      `${this.baseUrl}/workouts/${workoutId}/route-segment`,
      params,
    );
  }

  public updateRouteSegment(
    id: number,
    params: {
      name: string;
      notes?: string;
      category?: string;
      visibility?: 'public' | 'followers' | '' | 'private';
      description?: string;
      difficulty?: RouteSegmentDifficulty;
      bidirectional?: boolean;
      circular?: boolean;
    },
  ): Observable<APIResponse<RouteSegmentDetail>> {
    return this.http.put<APIResponse<RouteSegmentDetail>>(
      `${this.baseUrl}/route-segments/${id}`,
      params,
    );
  }

  public deleteRouteSegment(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/route-segments/${id}`,
    );
  }

  public refreshRouteSegment(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/route-segments/${id}/refresh`,
      {},
    );
  }

  public findRouteSegmentMatches(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/route-segments/${id}/matches`,
      {},
    );
  }

  public downloadRouteSegment(id: number | string): Observable<Blob> {
    return this.http.get(`${this.baseUrl}/route-segments/${id}/download`, {
      responseType: 'blob',
    });
  }

  public getRouteSegmentMatches(
    id: number | string,
    params?: { page?: number; per_page?: number; sort?: string },
  ): Observable<PaginatedAPIResponse<RouteSegmentMatch>> {
    return this.http.get<PaginatedAPIResponse<RouteSegmentMatch>>(
      `${this.baseUrl}/route-segments/${id}/matches`,
      {
        params: buildHttpParams({
          page: params?.page,
          per_page: params?.per_page,
          sort: params?.sort,
        }),
      },
    );
  }

  public likeRouteSegment(
    id: number,
  ): Observable<APIResponse<{ liked: boolean; like_count: number }>> {
    return this.http.post<APIResponse<{ liked: boolean; like_count: number }>>(
      `${this.baseUrl}/route-segments/${id}/like`,
      {},
    );
  }

  public unlikeRouteSegment(
    id: number,
  ): Observable<APIResponse<{ liked: boolean; like_count: number }>> {
    return this.http.delete<APIResponse<{ liked: boolean; like_count: number }>>(
      `${this.baseUrl}/route-segments/${id}/like`,
    );
  }

  public getRouteSegmentLikes(id: number | string): Observable<APIResponse<Like[]>> {
    return this.http.get<APIResponse<Like[]>>(`${this.baseUrl}/route-segments/${id}/likes`);
  }

  public getRouteSegmentPreviewUrl(id: number | string): string {
    return `${this.baseUrl}/route-segments/${id}/preview`;
  }

  public getRouteSegmentReplies(
    id: number | string,
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<WorkoutReply>> {
    return this.http.get<PaginatedAPIResponse<WorkoutReply>>(
      `${this.baseUrl}/route-segments/${id}/replies`,
      {
        params: buildHttpParams({ page: params?.page, per_page: params?.per_page }),
      },
    );
  }

  public createRouteSegmentReply(
    id: number,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> {
    return this.http.post<APIResponse<WorkoutReply>>(
      `${this.baseUrl}/route-segments/${id}/replies`,
      { content },
    );
  }

  public deleteRouteSegmentReply(id: number, replyId: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/route-segments/${id}/replies/${replyId}`);
  }
}
