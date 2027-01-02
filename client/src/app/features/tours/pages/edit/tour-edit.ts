import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { ToursApi } from '../../../../core/services/api';
import { Tour } from '../../../../core/types/tour';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { TourForm, TourFormData } from '../../components/tour-form/tour-form';

@Component({
  selector: 'app-tour-edit',
  imports: [AppIcon, TourForm, TranslatePipe],
  templateUrl: './tour-edit.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TourEdit implements OnInit {
  private api = inject(ToursApi);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private translate = inject(TranslateService);

  public readonly editMode = signal(false);
  public readonly tourId = signal<number | null>(null);
  public readonly tour = signal<Tour | null>(null);
  public readonly saving = signal(false);
  public readonly error = signal<string | null>(null);

  public ngOnInit(): void {
    const rawId = this.route.snapshot.paramMap.get('id');
    if (rawId) {
      const id = parseInt(rawId, 10);
      if (!Number.isNaN(id)) {
        this.editMode.set(true);
        this.tourId.set(id);
        void this.loadTour(id);
        return;
      }
    }

    this.editMode.set(false);
    this.tourId.set(null);
    this.tour.set(null);
  }

  private async loadTour(id: number): Promise<void> {
    try {
      const response = await firstValueFrom(this.api.getTour(id));
      if (response?.results) {
        this.tour.set(response.results);
      }
    } catch (err) {
      console.error('Failed to load tour:', err);
      this.error.set(this.translate.instant('Failed to load tour. Please try again.'));
    }
  }

  public async save(formData: TourFormData): Promise<void> {
    if (this.saving()) {
      return;
    }

    this.saving.set(true);
    this.error.set(null);

    try {
      const id = this.tourId();
      if (this.editMode() && id !== null) {
        await firstValueFrom(this.api.updateTour(id, formData));
        this.router.navigate(['/tours', id]);
      } else {
        const response = await firstValueFrom(this.api.createTour(formData));
        const createdId = response?.results?.id;
        if (createdId) {
          this.router.navigate(['/tours', createdId]);
        } else {
          this.router.navigate(['/tours']);
        }
      }
    } catch (err) {
      console.error(`Failed to ${this.editMode() ? 'update' : 'create'} tour:`, err);
      this.error.set(
        this.editMode()
          ? this.translate.instant('Failed to update tour. Please try again.')
          : this.translate.instant('Failed to create tour. Please try again.'),
      );
      this.saving.set(false);
    }
  }

  public cancel(): void {
    const id = this.tourId();
    if (this.editMode() && id !== null) {
      this.router.navigate(['/tours', id]);
    } else {
      this.router.navigate(['/tours']);
    }
  }
}
