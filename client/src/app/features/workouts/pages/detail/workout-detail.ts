import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { WorkoutMapComponent } from '../../components/workout-map/workout-map';
import { WorkoutChartComponent } from '../../components/workout-chart/workout-chart';
import { WorkoutBreakdownComponent } from '../../components/workout-breakdown/workout-breakdown';
import { WorkoutActions } from '../../components/workout-actions/workout-actions';
import { RouteSegmentMatchesComponent } from '../../components/route-segment-matches/route-segment-matches';
import { WorkoutClimbsComponent } from '../../components/workout-climbs/workout-climbs';
import { WorkoutZoneDistributionComponent } from '../../components/workout-zone-distribution/workout-zone-distribution';
import { WorkoutDetailDataService } from '../../services/workout-detail-data.service';
import { WorkoutDetailCoordinatorService } from '../../services/workout-detail-coordinator.service';
import { Workout } from '../../../../core/types/workout';
import { WorkoutRecordsComponent } from '../../components/workout-records/workout-records';
import { WorkoutPowerRecordsComponent } from '../../components/workout-power-records/workout-power-records';
import {
  NgbNav,
  NgbNavContent,
  NgbNavItem,
  NgbNavLinkButton,
  NgbNavOutlet,
} from '@ng-bootstrap/ng-bootstrap';
import { WorkoutStatisticsComponent } from '../../components/workout-statistics/workout-statistics';
import { WorkoutPlannedComponent } from '../../components/workout-planned/workout-planned';
import { getAverageSpeedLabel } from '../../../../core/i18n/statistics-labels';
import { getSportLabel, getSportSubtypeLabel } from '../../../../core/i18n/sport-labels';
import { User } from '../../../../core/services/user';
import { WorkoutPerformanceCurveComponent } from '../../components/workout-performance-curve/workout-performance-curve';
import { WorkoutCommentsComponent } from '../../components/workout-comments/workout-comments';
import { LikesList } from '../../../../core/components/likes-list/likes-list';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import {
  ImageLightbox,
  LightboxImage,
} from '../../../../core/components/image-lightbox/image-lightbox';

import { getMetricDef } from '../../../../core/config/metrics';
import { Like } from '../../../../core/types/like';
import { Avatar } from '../../../../core/components/avatar/avatar';

@Component({
  selector: 'app-workout-detail',
  imports: [
    Avatar,
    AppIcon,
    WorkoutMapComponent,
    WorkoutChartComponent,
    WorkoutBreakdownComponent,
    WorkoutActions,
    RouteSegmentMatchesComponent,
    RouterLink,
    WorkoutClimbsComponent,
    WorkoutZoneDistributionComponent,
    WorkoutRecordsComponent,
    WorkoutPowerRecordsComponent,
    WorkoutStatisticsComponent,
    WorkoutPlannedComponent,
    NgbNav,
    NgbNavOutlet,
    NgbNavItem,
    NgbNavLinkButton,
    NgbNavContent,
    WorkoutPerformanceCurveComponent,
    WorkoutCommentsComponent,
    ImageLightbox,
    LikesList,
    TranslatePipe,
    FormatSpeedPipe,
    FormatDatePipe,
    FormatDurationPipe,
    FormatDistancePipe,
    FormatElevationPipe,
  ],
  templateUrl: './workout-detail.html',
  styleUrl: './workout-detail.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutDetailPage implements OnInit {
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private userService = inject(User);

  // Inject services
  public dataService = inject(WorkoutDetailDataService);
  public coordinatorService = inject(WorkoutDetailCoordinatorService);
  public readonly hasWorkoutStatisticsTab = computed(() => {
    const details = this.dataService.workout()?.records?.details;
    return Boolean(details && details.distance && details.distance.length > 1);
  });
  public readonly isWorkoutOwner = computed(() => {
    const workout = this.dataService.workout();
    const userInfo = this.userService.getUserInfo()();

    if (!workout || !userInfo?.profile) {
      return false;
    }

    return workout.user?.id === userInfo.profile.id;
  });
  public readonly lightboxIndex = signal<number | null>(null);
  public readonly photoGalleryImages = computed<LightboxImage[]>(() => {
    const workoutName = this.dataService.workout()?.name || '';
    return this.dataService.userPhotos().map((att) => ({
      id: att.id,
      url: att.url,
      alt: att.filename || workoutName,
      caption: att.filename,
      canDelete: false,
    }));
  });
  public isAuthenticated(): boolean {
    return this.userService.isAuthenticated();
  }
  public readonly sportLabel = getSportLabel;
  public readonly sportSubtypeLabel = getSportSubtypeLabel;
  public readonly averageSpeedLabel = getAverageSpeedLabel;
  public readonly getMetricDef = getMetricDef;

  public constructor() {
    // React to interval selection changes
    // The effect ensures that changes to the coordinator service's selectedInterval
    // are propagated to all child components
    effect(() => {
      // Trigger change detection when interval selection changes
      this.coordinatorService.selectedInterval();
    });
  }

  private readonly destroyRef = inject(DestroyRef);
  private readonly translate = inject(TranslateService);

  public ngOnInit(): void {
    this.route.paramMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      const id = params.get('id');
      if (id) {
        this.coordinatorService.clearSelection();
        this.coordinatorService.selectHoverIndex(-1);
        this.dataService.clearWorkout();
        this.dataService.loadWorkout(id);
      } else {
        this.dataService.error.set(this.translate.instant('Invalid workout ID'));
        this.dataService.loading.set(false);
      }
    });
  }

  public goBack(): void {
    this.router.navigate(['/workouts']);
  }

  public onWorkoutUpdated(workout: Workout): void {
    // Reload the workout to get the updated state
    this.dataService.loadWorkout(workout.public_uuid || workout.id);
  }

  public openPhotoLightbox(index: number): void {
    this.lightboxIndex.set(index);
  }

  public closePhotoLightbox(): void {
    this.lightboxIndex.set(null);
  }

  public toggleLike(): void {
    void this.dataService.toggleLike();
  }

  public onWorkoutDeleted(): void {
    // Navigation is handled by the actions component
  }

  public likeAuthorName(like: Like): string {
    const userName = like.user?.name?.trim();
    if (userName) {
      return userName;
    }

    const userHandle = this.formatUserHandle(like);
    if (userHandle) {
      return userHandle;
    }

    if (like.actor_name) {
      return like.actor_name;
    }

    const parsed = this.parseActorIri(like.actor_iri);
    if (parsed?.username) {
      return `${parsed.username}@${parsed.host}`;
    }

    if (like.actor_iri) {
      return like.actor_iri;
    }

    return 'Unknown';
  }

  public likeInitial(like: Like): string {
    return (this.likeAuthorName(like).charAt(0) || '?').toUpperCase();
  }

  public hasLikeAvatar(like: Like): boolean {
    return !!(like.avatar_url && like.avatar_url.trim());
  }

  public likeHandle(like: Like): string {
    const userHandle = this.formatUserHandle(like);
    if (userHandle) {
      return `@${userHandle}`;
    }

    const parsed = this.parseActorIri(like.actor_iri);
    if (!parsed) {
      return '';
    }

    if (parsed.username) {
      return `@${parsed.username}@${parsed.host}`;
    }

    return like.actor_iri || '';
  }

  private formatUserHandle(like: Like): string {
    if (like.user?.handle) {
      return like.user.handle.replace(/^@/, '');
    }
    return like.user?.username?.trim() || '';
  }

  private parseActorIri(actorIri?: string): { host: string; username: string } | null {
    if (!actorIri) {
      return null;
    }

    try {
      const url = new URL(actorIri);
      const segments = url.pathname.split('/').filter((segment) => segment.length > 0);

      let username = '';
      const usersIndex = segments.findIndex((segment) => segment === 'users' || segment === 'u');
      if (usersIndex >= 0 && usersIndex + 1 < segments.length) {
        username = segments[usersIndex + 1];
      } else {
        const mentionSegment = segments.find((segment) => segment.startsWith('@'));
        if (mentionSegment) {
          username = mentionSegment.slice(1);
        } else if (segments.length > 0) {
          username = segments[segments.length - 1];
        }
      }

      username = decodeURIComponent(username).replace(/^@+/, '').trim();

      return {
        host: url.host,
        username,
      };
    } catch {
      return null;
    }
  }
}
