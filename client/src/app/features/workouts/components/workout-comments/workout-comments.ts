import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { form, FormField, FormRoot, required } from '@angular/forms/signals';
import { TranslatePipe } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { WorkoutReply } from '../../../../core/types/workout';
import { Api } from '../../../../core/services/api';
import { User } from '../../../../core/services/user';
import { Avatar } from '../../../../core/components/avatar/avatar';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';

@Component({
  selector: 'app-workout-comments',
  standalone: true,
  imports: [CommonModule, FormField, FormRoot, TranslatePipe, Avatar, AppIcon],
  templateUrl: './workout-comments.html',
  styleUrl: './workout-comments.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutCommentsComponent {
  public readonly workoutId = input.required<number | string>();

  private api = inject(Api);
  private user = inject(User);
  public isAuthenticated(): boolean {
    return this.user.isAuthenticated();
  }

  public readonly replies = signal<WorkoutReply[]>([]);
  public readonly commentModel = signal({
    content: '',
  });

  public readonly isSubmitting = signal(false);

  public readonly commentSignalForm = form(
    this.commentModel,
    (s) => {
      required(s.content);
    },
    {
      submission: {
        action: async () => {
          this.submitComment();
        },
      },
    },
  );

  public readonly page = signal(1);
  public readonly totalCount = signal(0);
  public readonly hasMore = signal(false);
  public readonly loadingReplies = signal(false);
  public readonly loadingMore = signal(false);
  public readonly canSubmit = computed(
    () =>
      this.commentModel().content.trim().length > 0 &&
      !this.isSubmitting() &&
      this.commentSignalForm().valid(),
  );
  private readonly perPage = 20;

  public constructor() {
    effect(() => {
      const workoutId = this.workoutId();
      if (workoutId) {
        void this.loadReplies(true);
      }
    });
  }

  public getAuthorName(reply: WorkoutReply): string {
    const userName = reply.user?.name?.trim();
    if (userName) {
      return userName;
    }

    const userHandle = this.formatUserHandle(reply);
    if (userHandle) {
      return userHandle;
    }
    if (reply.actor_name) {
      return reply.actor_name;
    }

    const parsed = this.parseActorIri(reply.actor_iri);
    if (parsed?.username) {
      return `${parsed.username}@${parsed.host}`;
    }

    if (reply.actor_iri) {
      return reply.actor_iri;
    }
    return 'Unknown';
  }

  public getPublishDate(reply: WorkoutReply): string {
    const date = reply.published_at || reply.created_at;
    if (!date) {
      return '';
    }
    return new Date(date).toLocaleDateString();
  }

  public isRemoteComment(reply: WorkoutReply): boolean {
    return !!reply.actor_iri;
  }

  public getAuthorHandle(reply: WorkoutReply): string {
    const userHandle = this.formatUserHandle(reply);
    if (userHandle) {
      return `@${userHandle}`;
    }

    const parsed = this.parseActorIri(reply.actor_iri);
    if (!parsed) {
      return '';
    }

    if (parsed.username) {
      return `@${parsed.username}@${parsed.host}`;
    }

    return reply.actor_iri || '';
  }

  public hasAvatarUrl(reply: WorkoutReply): boolean {
    return !!(reply.avatar_url && reply.avatar_url.trim());
  }

  public getInitial(reply: WorkoutReply): string {
    const name = this.getAuthorName(reply);
    return (name.charAt(0) || '?').toUpperCase();
  }

  private formatUserHandle(reply: WorkoutReply): string {
    if (reply.user?.handle) {
      return reply.user.handle.replace(/^@/, '');
    }
    return reply.user?.username?.trim() || '';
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

  public async loadMore(): Promise<void> {
    if (!this.hasMore() || this.loadingMore() || this.loadingReplies()) {
      return;
    }

    await this.loadReplies(false);
  }

  public canDeleteComment(reply: WorkoutReply): boolean {
    const u = this.user.getUserInfo()();
    if (!u) {
      return false;
    }
    if (u.profile?.admin) {
      return true;
    }
    return Boolean(reply.user?.username && reply.user.username === u.username);
  }

  public async deleteComment(reply: WorkoutReply): Promise<void> {
    try {
      await firstValueFrom(this.api.deleteReply(this.workoutId(), reply.id));
      this.replies.update((cur) => cur.filter((r) => r.id !== reply.id));
      this.totalCount.update((c) => Math.max(0, c - 1));
    } catch (error) {
      console.error('Failed to delete reply:', error);
    }
  }

  public async submitComment(): Promise<void> {
    const comment = this.commentModel().content.trim();
    if (!comment || this.isSubmitting() || this.commentSignalForm().invalid()) {
      return;
    }

    this.isSubmitting.set(true);
    try {
      const response = await firstValueFrom(this.api.createReply(this.workoutId(), comment));
      if (response?.results) {
        this.replies.update((currentReplies) => [response.results, ...currentReplies]);
        this.totalCount.update((count) => count + 1);
        this.commentModel.set({ content: '' });
      }
    } catch (error) {
      console.error('Failed to create reply:', error);
    } finally {
      this.isSubmitting.set(false);
    }
  }

  private async loadReplies(reset: boolean): Promise<void> {
    const workoutId = this.workoutId();
    if (!workoutId) {
      return;
    }

    if (reset) {
      this.loadingReplies.set(true);
      this.page.set(1);
    } else {
      this.loadingMore.set(true);
    }

    try {
      const targetPage = reset ? 1 : this.page() + 1;
      const response = await firstValueFrom(
        this.api.getWorkoutReplies(workoutId, { page: targetPage, per_page: this.perPage }),
      );

      if (reset) {
        this.replies.set(response?.results || []);
      } else {
        this.replies.update((currentReplies) => [...currentReplies, ...(response?.results || [])]);
      }

      this.page.set(response?.page || targetPage);
      this.totalCount.set(response?.total_count || this.replies().length);
      this.hasMore.set((response?.page || 1) < (response?.total_pages || 1));
    } catch (error) {
      console.error('Failed to load workout replies:', error);
      if (reset) {
        this.replies.set([]);
      }
      this.hasMore.set(false);
    } finally {
      this.loadingReplies.set(false);
      this.loadingMore.set(false);
    }
  }
}
