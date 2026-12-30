import { inject, Service } from '@angular/core';
import { HttpClient, HttpResponse } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import { Like } from '../../types/like';
import { MetricPreferences } from '../../types/user';
import {
  CalendarEvent,
  Workout,
  WorkoutAttachment,
  WorkoutBreakdown,
  WorkoutDetail,
  WorkoutListParams,
  WorkoutPreview,
  WorkoutRangeStats,
  WorkoutReply,
} from '../../types/workout';
import { API_BASE_URL, buildHttpParams } from './api-http';

export type WorkoutManualCreatePayload = {
  name: string;
  date: string;
  timezone: string;
  location?: string;
  duration_hours?: number;
  duration_minutes?: number;
  duration_seconds?: number;
  distance?: number;
  repetitions?: number;
  weight?: number;
  notes?: string;
  type: string;
  visibility?: '' | 'followers' | 'public';
  custom_type?: string;
  equipment_ids?: number[];
};

export type WorkoutUpdatePayload = {
  name?: string;
  date?: string;
  timezone?: string;
  location?: string;
  duration_hours?: number;
  duration_minutes?: number;
  duration_seconds?: number;
  distance?: number;
  repetitions?: number;
  weight?: number;
  notes?: string;
  type?: string;
  visibility?: '' | 'followers' | 'public';
  store_original_file?: boolean;
  metric_preferences?: MetricPreferences;
  purge_disabled_data?: boolean;
  custom_type?: string;
  equipment_ids?: number[];
};

@Service()
export class WorkoutsApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  public getWorkouts(params?: WorkoutListParams): Observable<PaginatedAPIResponse<Workout>> {
    return this.http.get<PaginatedAPIResponse<Workout>>(`${this.baseUrl}/workouts`, {
      params: buildHttpParams({
        page: params?.page,
        per_page: params?.per_page,
        type: params?.type,
        sub_type: params?.sub_type,
        active: params?.active,
        since: params?.since,
        order_by: params?.order_by,
        order_dir: params?.order_dir,
      }),
    });
  }

  public getWorkout(id: number | string): Observable<APIResponse<WorkoutDetail>> {
    return this.http.get<APIResponse<WorkoutDetail>>(`${this.baseUrl}/workouts/${id}`);
  }

  public getWorkoutBreakdown(
    id: number | string,
    params?: { count?: number; mode?: 'auto' | 'laps' | 'unit' | string },
  ): Observable<APIResponse<WorkoutBreakdown>> {
    return this.http.get<APIResponse<WorkoutBreakdown>>(
      `${this.baseUrl}/workouts/${id}/breakdown`,
      {
        params: buildHttpParams({ count: params?.count, mode: params?.mode }),
      },
    );
  }

  public getWorkoutRangeStats(
    id: number | string,
    params?: { start_index?: number; end_index?: number },
  ): Observable<APIResponse<WorkoutRangeStats>> {
    return this.http.get<APIResponse<WorkoutRangeStats>>(
      `${this.baseUrl}/workouts/${id}/stats-range`,
      {
        params: buildHttpParams({
          start_index: params?.start_index,
          end_index: params?.end_index,
        }),
      },
    );
  }

  public getRecentWorkouts(
    limit?: number,
    offset?: number,
    scope?: 'following' | 'global',
    handle?: string,
  ): Observable<APIResponse<Workout[]>> {
    return this.http.get<APIResponse<Workout[]>>(`${this.baseUrl}/workouts/recent`, {
      params: buildHttpParams({ limit, offset, scope, handle }),
    });
  }

  public getWorkoutFilterOptions(): Observable<
    APIResponse<{ types: string[]; sub_types_by_type: Record<string, string[]> }>
  > {
    return this.http.get<
      APIResponse<{ types: string[]; sub_types_by_type: Record<string, string[]> }>
    >(`${this.baseUrl}/workouts/filter-options`);
  }

  public createWorkoutFromFile(formData: FormData): Observable<APIResponse<Workout[]>> {
    return this.http.post<APIResponse<Workout[]>>(`${this.baseUrl}/workouts`, formData);
  }

  public previewWorkoutFiles(formData: FormData): Observable<APIResponse<WorkoutPreview[]>> {
    return this.http.post<APIResponse<WorkoutPreview[]>>(
      `${this.baseUrl}/workouts/preview`,
      formData,
    );
  }

  public createWorkoutManual(
    workout: WorkoutManualCreatePayload,
  ): Observable<APIResponse<Workout>> {
    return this.http.post<APIResponse<Workout>>(`${this.baseUrl}/workouts`, workout);
  }

  public updateWorkout(
    id: number,
    workout: WorkoutUpdatePayload,
  ): Observable<APIResponse<Workout>> {
    return this.http.put<APIResponse<Workout>>(`${this.baseUrl}/workouts/${id}`, workout);
  }

  public deleteWorkout(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(`${this.baseUrl}/workouts/${id}`);
  }

  public downloadWorkoutsZip(ids: number[]): Observable<Blob> {
    const params = ids.map((id) => `ids=${id}`).join('&');
    return this.http.get(`${this.baseUrl}/workouts/download-zip?${params}`, {
      responseType: 'blob',
    });
  }

  public addEquipmentToWorkouts(
    workoutIds: number[],
    equipmentIds: number[],
  ): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/workouts/add-equipment`,
      {
        workout_ids: workoutIds,
        equipment_ids: equipmentIds,
      },
    );
  }

  public toggleWorkoutLock(id: number): Observable<APIResponse<Workout>> {
    return this.http.post<APIResponse<Workout>>(`${this.baseUrl}/workouts/${id}/toggle-lock`, {});
  }

  public refreshWorkout(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/workouts/${id}/refresh`,
      {},
    );
  }

  public republishWorkout(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/workouts/${id}/republish`,
      {},
    );
  }

  public uploadWorkoutAttachments(
    workoutId: number,
    files: File[],
  ): Observable<APIResponse<WorkoutAttachment[]>> {
    const formData = new FormData();
    files.forEach((file) => formData.append('file', file));
    return this.http.post<APIResponse<WorkoutAttachment[]>>(
      `${this.baseUrl}/workouts/${workoutId}/attachments`,
      formData,
    );
  }

  public deleteWorkoutAttachment(
    workoutId: number,
    attachmentId: number,
  ): Observable<APIResponse<WorkoutAttachment[]>> {
    return this.http.delete<APIResponse<WorkoutAttachment[]>>(
      `${this.baseUrl}/workouts/${workoutId}/attachments/${attachmentId}`,
    );
  }

  public likeWorkout(
    id: number,
  ): Observable<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>> {
    return this.http.post<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>>(
      `${this.baseUrl}/workouts/${id}/like`,
      {},
    );
  }

  public unlikeWorkout(
    id: number,
  ): Observable<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>> {
    return this.http.delete<
      APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>
    >(`${this.baseUrl}/workouts/${id}/like`);
  }

  public getWorkoutLikes(workoutId: number | string): Observable<APIResponse<Like[]>> {
    return this.http.get<APIResponse<Like[]>>(`${this.baseUrl}/workouts/${workoutId}/likes`);
  }

  public createReply(
    workoutId: number | string,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> {
    return this.http.post<APIResponse<WorkoutReply>>(
      `${this.baseUrl}/workouts/${workoutId}/replies`,
      { content },
    );
  }

  public updateReply(
    workoutId: number | string,
    replyId: number,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> {
    return this.http.put<APIResponse<WorkoutReply>>(
      `${this.baseUrl}/workouts/${workoutId}/replies/${replyId}`,
      { content },
    );
  }

  public deleteReply(workoutId: number | string, replyId: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/workouts/${workoutId}/replies/${replyId}`);
  }

  public getWorkoutReplies(
    workoutId: number | string,
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<WorkoutReply>> {
    return this.http.get<PaginatedAPIResponse<WorkoutReply>>(
      `${this.baseUrl}/workouts/${workoutId}/replies`,
      {
        params: buildHttpParams({ page: params?.page, per_page: params?.per_page }),
      },
    );
  }

  public downloadWorkout(id: number | string): Observable<HttpResponse<Blob>> {
    return this.http.get(`${this.baseUrl}/workouts/${id}/download`, {
      observe: 'response',
      responseType: 'blob',
    });
  }

  public getCalendarEvents(params?: {
    handle?: string;
    start?: string;
    end?: string;
    timeZone?: string;
  }): Observable<APIResponse<CalendarEvent[]>> {
    return this.http.get<APIResponse<CalendarEvent[]>>(`${this.baseUrl}/workouts/calendar`, {
      params: buildHttpParams({
        start: params?.start,
        end: params?.end,
        timeZone: params?.timeZone,
        handle: params?.handle,
      }),
    });
  }
}
