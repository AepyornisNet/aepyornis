import { computed, DestroyRef, inject, Injectable, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { SwUpdate } from '@angular/service-worker';

export type UpdateCheckResult = 'idle' | 'up-to-date' | 'update-available' | 'error';

const CHECK_FEEDBACK_DURATION_MS = 4000;

@Injectable({
  providedIn: 'root',
})
export class PwaUpdateService {
  private readonly swUpdate = inject(SwUpdate, { optional: true });
  private readonly destroyRef = inject(DestroyRef);

  private knownVersionSha: string | null = null;
  private feedbackTimer?: ReturnType<typeof setTimeout>;

  public readonly updateAvailable = signal(false);
  public readonly unrecoverable = signal(false);
  public readonly dismissed = signal(false);
  public readonly checking = signal(false);
  public readonly checkResult = signal<UpdateCheckResult>('idle');

  public readonly isEnabled = computed(() => Boolean(this.swUpdate?.isEnabled));
  public readonly showBanner = computed(
    () => !this.dismissed() && (this.updateAvailable() || this.unrecoverable()),
  );

  public constructor() {
    this.destroyRef.onDestroy(() => this.clearFeedbackTimer());

    if (!this.swUpdate?.isEnabled) {
      return;
    }

    this.swUpdate.versionUpdates
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((event) => {
        if (event.type === 'VERSION_READY') {
          this.clearFeedbackTimer();
          this.updateAvailable.set(true);
          this.dismissed.set(false);
          this.checkResult.set('update-available');
        }
      });

    this.swUpdate.unrecoverable
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.clearFeedbackTimer();
        this.unrecoverable.set(true);
        this.dismissed.set(false);
      });
  }

  public onServerVersion(versionSha: string): void {
    const normalized = versionSha.trim();
    if (!normalized) {
      return;
    }

    if (this.knownVersionSha === null) {
      this.knownVersionSha = normalized;
      return;
    }

    if (this.knownVersionSha !== normalized) {
      this.knownVersionSha = normalized;
      void this.checkForUpdate();
    }
  }

  public async checkForUpdate(): Promise<boolean> {
    if (!this.swUpdate?.isEnabled || this.checking()) {
      return false;
    }

    this.clearFeedbackTimer();
    this.checking.set(true);

    try {
      const updateFound = await this.swUpdate.checkForUpdate();
      if (updateFound || this.updateAvailable()) {
        this.checkResult.set('update-available');
        return true;
      }

      this.checkResult.set('up-to-date');
      this.scheduleFeedbackReset();
      return false;
    } catch (err) {
      console.error('Failed to check for app updates:', err);
      this.checkResult.set('error');
      this.scheduleFeedbackReset();
      return false;
    } finally {
      this.checking.set(false);
    }
  }

  public async activateAndReload(): Promise<void> {
    if (this.swUpdate?.isEnabled && this.updateAvailable()) {
      try {
        await this.swUpdate.activateUpdate();
      } catch (err) {
        console.error('Failed to activate app update:', err);
      }
    }

    this.reloadPage();
  }

  public dismiss(): void {
    this.dismissed.set(true);
  }

  protected reloadPage(): void {
    document.location.reload();
  }

  private scheduleFeedbackReset(): void {
    this.clearFeedbackTimer();
    this.feedbackTimer = setTimeout(() => {
      if (this.checkResult() === 'up-to-date' || this.checkResult() === 'error') {
        this.checkResult.set('idle');
      }
    }, CHECK_FEEDBACK_DURATION_MS);
  }

  private clearFeedbackTimer(): void {
    if (this.feedbackTimer !== undefined) {
      clearTimeout(this.feedbackTimer);
      this.feedbackTimer = undefined;
    }
  }
}
