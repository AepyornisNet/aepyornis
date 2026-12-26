import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  OnInit,
  signal,
  TemplateRef,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { FormsModule } from '@angular/forms';
import { NgbModal } from '@ng-bootstrap/ng-bootstrap';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { User } from '../../../../core/services/user';
import { RouteSegmentDetail, RouteSegmentMatch } from '../../../../core/types/route-segment';
import { WorkoutReply } from '../../../../core/types/workout';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Avatar } from '../../../../core/components/avatar/avatar';
import { LikesList } from '../../../../core/components/likes-list/likes-list';
import { RouteSegmentActionsComponent } from '../../../route-segments/components/route-segment-actions/route-segment-actions';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { RouteSegmentMapComponent } from '../../components/route-segment-map/route-segment-map';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { getMetricDef } from '../../../../core/config/metrics';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { saveBlob } from '../../../../core/utils/file-saver';
import { Like } from '../../../../core/types/like';

@Component({
  selector: 'app-route-segment-detail',
  imports: [
    FormsModule,
    RouterLink,
    AppIcon,
    Avatar,
    RouteSegmentActionsComponent,
    TranslatePipe,
    RouteSegmentMapComponent,
    LikesList,
    FormatDistancePipe,
    FormatElevationPipe,
    FormatDurationPipe,
    FormatSpeedPipe,
    FormatDatePipe,
  ],
  templateUrl: './route-segment-detail.html',
  styleUrl: './route-segment-detail.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RouteSegmentDetailPage implements OnInit {
  public readonly getMetricDef = getMetricDef;
  public readonly sportLabel = getSportLabel;
  private api = inject(Api);
  private user = inject(User);
  private modalService = inject(NgbModal);
  private route = inject(ActivatedRoute);
  private router = inject(Router);

  public readonly likesModalTemplate = viewChild<TemplateRef<unknown>>('likesModal');

  public readonly routeSegment = signal<RouteSegmentDetail | null>(null);
  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);

  // Likes state
  public readonly likeCount = signal(0);
  public readonly hasLiked = signal(false);
  public readonly isLiking = signal(false);
  public readonly loadingLikes = signal(false);
  public readonly likersList = signal<Like[]>([]);

  // Matches state
  public readonly matches = signal<RouteSegmentMatch[]>([]);
  public readonly matchesLoading = signal(false);
  public readonly matchesPage = signal(1);
  public readonly matchesPerPage = signal(10);
  public readonly matchesTotalCount = signal(0);
  public readonly matchesTotalPages = signal(1);
  public readonly matchesSort = signal<'best' | 'newest'>('best');

  // Replies state
  public readonly replies = signal<WorkoutReply[]>([]);
  public readonly loadingReplies = signal(false);
  public readonly replyContent = signal('');
  public readonly submittingReply = signal(false);
  public isAuthenticated(): boolean {
    return this.user.isAuthenticated();
  }

  private readonly destroyRef = inject(DestroyRef);
  private readonly translate = inject(TranslateService);

  public ngOnInit(): void {
    this.route.params.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      const id = params['id'];
      if (id) {
        this.loadRouteSegment(id);
        this.loadReplies(id);
      }
    });
  }

  public async loadReplies(id: string | number): Promise<void> {
    this.loadingReplies.set(true);
    try {
      const resp = await firstValueFrom(
        this.api.getRouteSegmentReplies(id, { page: 1, per_page: 50 }),
      );
      this.replies.set(resp?.results ?? []);
    } catch {
      this.replies.set([]);
    } finally {
      this.loadingReplies.set(false);
    }
  }

  public async submitReply(): Promise<void> {
    const seg = this.routeSegment();
    const content = this.replyContent().trim();
    if (!seg || !content || this.submittingReply()) {
      return;
    }
    this.submittingReply.set(true);
    try {
      const resp = await firstValueFrom(this.api.createRouteSegmentReply(seg.id, content));
      if (resp?.results) {
        this.replies.update((cur) => [resp.results, ...cur]);
        this.replyContent.set('');
      }
    } finally {
      this.submittingReply.set(false);
    }
  }

  public canDeleteReply(reply: WorkoutReply): boolean {
    const u = this.user.getUserInfo()();
    if (!u) {
      return false;
    }
    if (u.profile?.admin || this.routeSegment()?.can_edit) {
      return true;
    }
    return Boolean(reply.user?.username && reply.user.username === u.username);
  }

  public async deleteReply(reply: WorkoutReply): Promise<void> {
    const seg = this.routeSegment();
    if (!seg) {
      return;
    }
    await firstValueFrom(this.api.deleteRouteSegmentReply(seg.id, reply.id));
    this.replies.update((cur) => cur.filter((r) => r.id !== reply.id));
  }

  public async loadRouteSegment(id: string | number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getRouteSegment(id));

      if (response && response.results) {
        const seg = response.results;
        this.routeSegment.set(seg);
        this.likeCount.set(seg.like_count || 0);
        this.hasLiked.set(!!seg.has_liked);

        this.loadMatches(id, 1, this.matchesSort());
      }
    } catch (err) {
      console.error('Failed to load route segment:', err);
      this.error.set(this.translate.instant('Failed to load route segment. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public async loadMatches(
    id: string | number,
    page: number,
    sort: 'best' | 'newest',
  ): Promise<void> {
    this.matchesLoading.set(true);
    this.matchesPage.set(page);

    try {
      const res = await firstValueFrom(
        this.api.getRouteSegmentMatches(id, { page, per_page: this.matchesPerPage(), sort }),
      );
      if (res && res.results) {
        this.matches.set(res.results);
        this.matchesTotalCount.set(res.total_count || res.results.length);
        this.matchesTotalPages.set(res.total_pages || 1);
      }
    } catch (err) {
      console.error('Failed to load matches:', err);
    } finally {
      this.matchesLoading.set(false);
    }
  }

  public changeMatchesSort(sort: 'best' | 'newest'): void {
    if (this.matchesSort() === sort) {
      return;
    }
    this.matchesSort.set(sort);
    const seg = this.routeSegment();
    if (seg) {
      this.loadMatches(seg.id, 1, sort);
    }
  }

  public changeMatchesPage(page: number): void {
    if (page < 1 || page > this.matchesTotalPages()) {
      return;
    }
    const seg = this.routeSegment();
    if (seg) {
      this.loadMatches(seg.id, page, this.matchesSort());
    }
  }

  public toggleLike(): void {
    const seg = this.routeSegment();
    if (!seg || this.isLiking()) {
      return;
    }

    this.isLiking.set(true);
    const id = seg.id;

    if (this.hasLiked()) {
      this.api.unlikeRouteSegment(id).subscribe({
        next: (res) => {
          this.hasLiked.set(false);
          this.likeCount.set(res.results.like_count);
          this.isLiking.set(false);
        },
        error: () => this.isLiking.set(false),
      });
    } else {
      this.api.likeRouteSegment(id).subscribe({
        next: (res) => {
          this.hasLiked.set(true);
          this.likeCount.set(res.results.like_count);
          this.isLiking.set(false);
        },
        error: () => this.isLiking.set(false),
      });
    }
  }

  public openLikersModal(): void {
    const seg = this.routeSegment();
    if (!seg) {
      return;
    }
    this.loadingLikes.set(true);
    this.api.getRouteSegmentLikes(seg.id).subscribe({
      next: (res) => {
        this.likersList.set(res.results || []);
        this.loadingLikes.set(false);
      },
      error: (err) => {
        console.error('Failed to fetch likers', err);
        this.loadingLikes.set(false);
      },
    });

    const template = this.likesModalTemplate();
    if (template) {
      this.modalService.open(template, { centered: true, scrollable: true });
    }
  }

  public onRouteSegmentUpdated(): void {
    const id = this.route.snapshot.params['id'];
    if (id) {
      this.loadRouteSegment(id);
    }
  }

  public onRouteSegmentDeleted(): void {
    // Navigation handled by actions component
  }

  public onDownloadFile(): void {
    const segment = this.routeSegment();
    if (!segment) {
      return;
    }

    this.api.downloadRouteSegment(segment.id).subscribe({
      next: (blob) => {
        saveBlob(blob, segment.filename || `route_segment_${segment.id}.gpx`);
      },
      error: (err) => {
        console.error('Failed to download route segment file:', err);
      },
    });
  }

  public goBack(): void {
    this.router.navigate(['/route-segments']);
  }
}
